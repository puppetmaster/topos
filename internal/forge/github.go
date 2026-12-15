package forge

import (
	"context"
	"strings"

	"github.com/puppetmaster/topos/internal/github"
)

// gitHub : la forge GitHub, sur le client de internal/github.
type gitHub struct{ c *github.Client }

// NewGitHub : la forge GitHub (c nil : github.com).
func NewGitHub(c *github.Client) Forge {
	if c == nil {
		c = github.New()
	}
	return gitHub{c}
}

func (g gitHub) Kind() string { return KindGitHub }
func (g gitHub) Name() string { return "GitHub" }

func (g gitHub) User(ctx context.Context, token string) (User, error) {
	u, err := g.c.User(ctx, token)
	return User{Login: u.Login, Name: u.Name}, err
}

func repoOfGH(r github.Repo) Repo {
	return Repo{Owner: r.Owner.Login, Name: r.Name, Private: r.Private, CanPush: r.Permissions.Push}
}

func (g gitHub) GetRepo(ctx context.Context, token, owner, name string) (Repo, error) {
	r, err := g.c.GetRepo(ctx, token, owner, name)
	return repoOfGH(r), err
}

func (g gitHub) ListRepos(ctx context.Context, token string) ([]Repo, error) {
	rs, err := g.c.ListRepos(ctx, token)
	out := make([]Repo, 0, len(rs))
	for _, r := range rs {
		out = append(out, repoOfGH(r))
	}
	return out, err
}

func (g gitHub) CreateRepo(ctx context.Context, token, org, name, desc string, private bool) (Repo, error) {
	r, err := g.c.CreateRepo(ctx, token, org, name, desc, private)
	return repoOfGH(r), err
}

func (g gitHub) Remote(owner, name string) string {
	return "https://github.com/" + owner + "/" + name + ".git"
}
func (g gitHub) RepoOf(remote string) (string, string, bool) { return github.RepoOf(remote) }
func (g gitHub) GitEnv(a Account) []string                   { return github.GitEnv(a.Token) }
func (g gitHub) PagesBranch() string                         { return "gh-pages" }

func (g gitHub) PagesURL(owner, name string) string {
	o := strings.ToLower(owner)
	if strings.EqualFold(name, o+".github.io") {
		return "https://" + o + ".github.io/"
	}
	return "https://" + o + ".github.io/" + name + "/"
}

func (g gitHub) EnablePages(ctx context.Context, token, owner, name, branch string) (string, error) {
	return g.c.EnablePages(ctx, token, owner, name, branch)
}

func (g gitHub) PagesLive(ctx context.Context, token, owner, name, commit string) (bool, string, error) {
	b, err := g.c.LatestPagesBuild(ctx, token, owner, name)
	if err != nil || commit == "" || !strings.HasPrefix(b.Commit, commit) {
		return false, "", err
	}
	switch b.Status {
	case "built":
		return true, "", nil
	case "errored":
		return false, b.Error.Message, nil
	}
	return false, "", nil
}

// Client : le client GitHub (connexion par code, publication automatique).
func (g gitHub) Client() *github.Client { return g.c }

func (g gitHub) Contents(ctx context.Context, token, owner, name, path string) ([]byte, []Entry, error) {
	return g.c.Contents(ctx, token, owner, name, path)
}
