package editor

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
)

// Publication automatique par GitHub Actions : à chaque envoi des données, GitHub
// reconstruit le site du topo et le publie, sans passer par la machine.
//
// L'activation (compte connecté, données reliées à un dépôt GitHub, site déjà publié une
// fois dans un dépôt GitHub) :
//   - crée une paire de clés SSH : la publique devient une clé de déploiement (écriture)
//     du dépôt du site, la privée un secret d'Actions du dépôt des données (chiffré pour
//     ce dépôt). Elle ne donne accès qu'au dépôt du site, et ne reste pas sur la machine ;
//   - écrit le workflow .github/workflows/topo-site-<topo>.yml dans le dépôt des données
//     et le versionne ; l'envoi des données qui suit le met en service.
//
// Le workflow extrait les données et le code de topo (dépôt public, version de cet
// éditeur), installe Typst, construit le site (et le PDF) et le publie par
// scripts/publish-pages.sh, comme le bouton « Publier le site ».
//
//	POST /api/publish/auto {enabled} -> {auto}   (et /api/t/{topo}/publish/auto)

// githubHostKey : clé d'hôte SSH publiée par GitHub (vérifiée par le workflow, jamais
// acceptée à l'aveugle).
const githubHostKey = "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"

var (
	wfPathRe = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,300}$`)
	semverRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
)

type autoNames struct{ File, Secret, KeyTitle string }

func (s *scope) autoNames(dataRepo string) autoNames {
	k := s.v.key
	return autoNames{
		File:     ".github/workflows/topo-site-" + k + ".yml",
		Secret:   "TOPO_SITE_KEY_" + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(k)),
		KeyTitle: "topo : publication automatique depuis " + dataRepo,
	}
}

// autoState : publication automatique en service pour ce topo (le workflow existe dans
// le dépôt des données).
func (s *scope) autoState() bool {
	repo, err := s.repo()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(repo.Root, filepath.FromSlash(s.autoNames("").File)))
	return err == nil
}

type workflowData struct {
	Title, File, Secret, TopoPath, SiteRepo, PagesBranch, DataBranch, ToposRef, BuildFlag, HostKey string
}

var workflowTmpl = template.Must(template.New("wf").Delims("[[", "]]").Parse(`# Publication automatique du site « [[.Title]] » : fichier créé par topo
# (éditeur, « Envoyer sur GitHub », case « Publier automatiquement à chaque envoi »).
# À chaque envoi des données sur [[.DataBranch]], GitHub reconstruit le site et le publie
# sur la branche [[.PagesBranch]] de [[.SiteRepo]]. Pour l'arrêter : décochez la case
# (ce fichier, la clé de déploiement et le secret [[.Secret]] sont retirés).
name: publication du site ([[.Title]])

on:
  push:
    branches:
      - [[.DataBranch]]
  workflow_dispatch:

permissions:
  contents: read

concurrency:
  group: topo-site-[[.File]]
  cancel-in-progress: true

env:
  TOPO_CACHE_DIR: ${{ github.workspace }}/.topo-cache

jobs:
  publier:
    runs-on: ubuntu-latest
    timeout-minutes: 45
    steps:
      - name: Extraire les données
        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          path: data
          persist-credentials: false

      - name: Extraire topo ([[.ToposRef]])
        uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          repository: puppetmaster/topos
          ref: [[.ToposRef]]
          path: topos
          persist-credentials: false

      - name: Installer Go
        uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          go-version-file: topos/go.mod
          cache-dependency-path: topos/go.sum

      - name: Installer Typst (release officielle, somme vérifiée)
        run: |
          bash topos/scripts/install-typst.sh "$RUNNER_TEMP/typst-bin"
          echo "$RUNNER_TEMP/typst-bin" >> "$GITHUB_PATH"

      - name: Cache d'images
        uses: actions/cache@55cc8345863c7cc4c66a329aec7e433d2d1c52a9 # v6.1.0
        with:
          path: ${{ env.TOPO_CACHE_DIR }}
          key: topo-img-${{ runner.os }}-${{ hashFiles('data/**/images/**') }}
          restore-keys: |
            topo-img-${{ runner.os }}-

      - name: Compiler topo
        working-directory: topos
        run: go build -trimpath -o "$RUNNER_TEMP/croquis" ./cmd/croquis

      - name: Vérifier le topo
        run: '"$RUNNER_TEMP/croquis" check [[.TopoPath]]'

      - name: Construire le site
        run: '"$RUNNER_TEMP/croquis" build [[.TopoPath]] [[.BuildFlag]] -o "$RUNNER_TEMP/out"'

      # Clé de déploiement du dépôt du site (écriture sur ce seul dépôt) ; clé d'hôte de
      # GitHub vérifiée.
      - name: Publier sur [[.SiteRepo]] ([[.PagesBranch]])
        env:
          SITE_KEY: ${{ secrets.[[.Secret]] }}
          PAGES_URL: git@github.com:[[.SiteRepo]].git
          PAGES_BRANCH: [[.PagesBranch]]
          PAGES_MESSAGE: Publication du topo (${{ github.sha }})
        run: |
          if [ -z "$SITE_KEY" ]; then echo "::error::secret [[.Secret]] absent : réactivez la publication automatique dans topo"; exit 1; fi
          install -m 600 /dev/null "$RUNNER_TEMP/site_key"
          printf '%s\n' "$SITE_KEY" > "$RUNNER_TEMP/site_key"
          echo '[[.HostKey]]' > "$RUNNER_TEMP/known_hosts"
          export GIT_SSH_COMMAND="ssh -i $RUNNER_TEMP/site_key -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=$RUNNER_TEMP/known_hosts"
          bash topos/scripts/publish-pages.sh "$RUNNER_TEMP/out/site"
          rm -f "$RUNNER_TEMP/site_key"
`))

// renderWorkflow : texte du workflow (valeurs déjà validées).
func renderWorkflow(d workflowData) ([]byte, error) {
	var b bytes.Buffer
	if err := workflowTmpl.Execute(&b, d); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// newDeployKey : paire ed25519 ; clé publique au format authorized_keys, privée au format
// OpenSSH (« openssh-key-v1 », sans phrase de passe), écrits avec la seule bibliothèque standard.
func newDeployKey(comment string) (public string, private []byte, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, err
	}
	str := func(b []byte) []byte { return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...) } //nolint:gosec // champs de quelques dizaines d'octets
	cat := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	pubBlob := cat(str([]byte("ssh-ed25519")), str(pub))
	var check [4]byte
	if _, err := rand.Read(check[:]); err != nil {
		return "", nil, err
	}
	body := cat(check[:], check[:], str([]byte("ssh-ed25519")), str(pub), str(priv), str([]byte(comment)))
	for i := byte(1); len(body)%8 != 0; i++ { // bourrage 1, 2, 3… jusqu'à un multiple de 8
		body = append(body, i)
	}
	key := cat([]byte("openssh-key-v1\x00"), str([]byte("none")), str([]byte("none")), str(nil),
		binary.BigEndian.AppendUint32(nil, 1), str(pubBlob), str(body))
	public = "ssh-ed25519 " + base64.StdEncoding.EncodeToString(pubBlob) + " " + comment
	return public, pem.EncodeToMemory(&pem.Block{Type: "OPENSSH PRIVATE KEY", Bytes: key}), nil
}

func (s *scope) handlePublishAuto(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if s.provisional(w) {
		return
	}
	acct := s.gh.account()
	if acct == nil {
		apiError(w, 400, "connectez d'abord votre compte GitHub")
		return
	}
	if s.gh.forge(acct).Kind() != forge.KindGitHub {
		apiError(w, 400, "la publication automatique n'existe que sur GitHub")
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	repo, err := s.repo()
	if err != nil {
		apiError(w, 400, "reliez d'abord les données à un dépôt GitHub")
		return
	}
	dOwner, dName, ok := s.gh.repoOf(repo.Remote())
	if !ok {
		apiError(w, 400, "les données doivent être reliées à un dépôt GitHub (https) : reliez-les dans la partie « Données »")
		return
	}
	if t.Publish == nil {
		apiError(w, 400, "publiez d'abord le site une fois sur GitHub")
		return
	}
	sOwner, sName, ok := s.gh.repoOf(t.Publish.Git)
	if !ok {
		apiError(w, 400, "le site doit être publié dans un dépôt GitHub (https) pour la publication automatique")
		return
	}
	names := s.autoNames(dOwner + "/" + dName)
	wfAbs := filepath.Join(repo.Root, filepath.FromSlash(names.File))
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	c := s.gh.cfg.Client

	if !req.Enabled {
		var errs []error
		errs = append(errs, c.DeleteSecret(ctx, acct.Token, dOwner, dName, names.Secret))
		errs = append(errs, c.DeleteDeployKey(ctx, acct.Token, sOwner, sName, names.KeyTitle))
		if err := os.Remove(wfAbs); err == nil {
			_, cerr := repo.Commit("Publication automatique du site arrêtée", s.author(), wfAbs)
			if cerr != nil && !errors.Is(cerr, history.ErrNothing) {
				errs = append(errs, cerr)
			}
		} else if !os.IsNotExist(err) {
			errs = append(errs, err)
		}
		if err := errors.Join(errs...); err != nil {
			apiError(w, 502, "%s", scrubPaths(err.Error()))
			return
		}
		s.broadcast("history")
		writeJSON(w, 200, map[string]any{"auto": false})
		return
	}

	scopes, err := c.Scopes(ctx, acct.Token)
	if err != nil {
		apiError(w, 502, "%v", err)
		return
	}
	if !github.HasScope(scopes, "workflow") {
		apiError(w, 403, "votre connexion GitHub date d'avant cette option : déconnectez-vous puis reconnectez-vous (droit « workflow »)")
		return
	}
	branch, err := repo.Branch()
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	rel, err := filepath.Rel(repo.Root, s.dir)
	if err != nil {
		apiError(w, 500, "%s", scrubPaths(err.Error()))
		return
	}
	topoPath := "data"
	if rel = filepath.ToSlash(rel); rel != "." {
		topoPath += "/" + rel
	}
	if strings.Contains(rel, "..") || !wfPathRe.MatchString(topoPath) {
		apiError(w, 400, "chemin du topo dans le dépôt non pris en charge : %s", rel)
		return
	}
	ref := "main"
	if semverRe.MatchString(s.opts.Version) {
		ref = s.opts.Version
	}
	flag := "-site"
	if t.Publish.PDF {
		flag = "-site-pdf"
	}
	title := strings.NewReplacer("\n", " ", "\r", " ", "'", "’", `"`, "”", "`", "’").Replace(t.Title)
	if title == "" {
		title = s.v.key
	}
	wf, err := renderWorkflow(workflowData{Title: title, File: names.File, Secret: names.Secret, TopoPath: topoPath,
		SiteRepo: sOwner + "/" + sName, PagesBranch: t.Publish.BranchName(), DataBranch: branch, ToposRef: ref, BuildFlag: flag, HostKey: githubHostKey})
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	pub, priv, err := newDeployKey("topo " + names.KeyTitle)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if err := c.AddDeployKey(ctx, acct.Token, sOwner, sName, names.KeyTitle, pub, false); err != nil {
		apiError(w, 502, "clé de déploiement du dépôt du site : %v", err)
		return
	}
	if err := c.SetSecret(ctx, acct.Token, dOwner, dName, names.Secret, priv); err != nil {
		apiError(w, 502, "secret du dépôt des données : %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(wfAbs), 0o755); err != nil {
		apiError(w, 500, "%s", scrubPaths(err.Error()))
		return
	}
	if err := os.WriteFile(wfAbs, wf, 0o644); err != nil {
		apiError(w, 500, "%s", scrubPaths(err.Error()))
		return
	}
	if _, err := repo.Commit(fmt.Sprintf("Publication automatique du site (%s)", sOwner+"/"+sName), s.author(), wfAbs); err != nil && !errors.Is(err, history.ErrNothing) {
		apiError(w, 500, "%s", scrubPaths(err.Error()))
		return
	}
	s.logf("publication automatique de %s vers %s/%s activée", s.v.key, sOwner, sName)
	s.broadcast("history")
	writeJSON(w, 200, map[string]any{"auto": true})
}
