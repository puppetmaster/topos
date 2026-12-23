package imgproc

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Job : une image source et les largeurs à en tirer (même appel que Variants).
type Job struct {
	Src     string
	Widths  []int
	Quality int
}

// MaxWorkers plafonne le parallélisme de Warm : au-delà, la mémoire (un
// redimensionnement garde plusieurs centaines de Mo) et le disque limitent plus
// que le processeur ne gagne.
const MaxWorkers = 8

// Workers : nombre de tâches parallèles de Warm (n ≤ 0 : $TOPO_IMG_WORKERS,
// sinon le nombre de processeurs ; au plus MaxWorkers).
func Workers(n int) int {
	if n <= 0 {
		n = defaultWorkers()
	}
	return max(1, min(n, MaxWorkers))
}

// Warm calcule les variantes de jobs en parallèle (workers tâches au plus ; ≤ 0 :
// min(CPU, MaxWorkers)) ; les appels suivants à Variants les trouvent dans le
// cache. La mémoire reste bornée (voir memBudget). Les jobs identiques sont
// regroupés ; un job en erreur n'arrête pas les autres : la première erreur de
// chaque image est renvoyée (jointe), et ce sont les appels normaux à Variants
// qui la rapporteront à l'endroit où l'image est utilisée.
func (c *Cache) Warm(ctx context.Context, jobs []Job, workers int) error {
	seen := map[string]bool{}
	var todo []Job
	for _, j := range jobs {
		if j.Src == "" {
			continue
		}
		k := j.Src + "|" + strconv.Itoa(j.Quality) + "|" + joinInts(j.Widths)
		if seen[k] {
			continue
		}
		seen[k] = true
		todo = append(todo, j)
	}
	if len(todo) == 0 {
		return nil
	}
	n := min(Workers(workers), len(todo))
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
		next = make(chan Job)
	)
	for range n {
		wg.Go(func() {
			for j := range next {
				if _, err := c.Variants(j.Src, j.Widths, j.Quality); err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}
		})
	}
feed:
	for _, j := range todo {
		select {
		case next <- j:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.Join(errs...)
}

func joinInts(v []int) string {
	var b strings.Builder
	for _, n := range v {
		b.WriteString(strconv.Itoa(n))
		b.WriteByte(',')
	}
	return b.String()
}

// flights regroupe les calculs identiques lancés en même temps (singleflight).
type flights struct {
	mu sync.Mutex
	m  map[string]*flight
}

type flight struct {
	done chan struct{}
	err  error
}

func (f *flights) do(key string, fn func() error) error {
	f.mu.Lock()
	if f.m == nil {
		f.m = map[string]*flight{}
	}
	if cur, ok := f.m[key]; ok {
		f.mu.Unlock()
		<-cur.done
		return cur.err
	}
	cur := &flight{done: make(chan struct{})}
	f.m[key] = cur
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.m, key)
		f.mu.Unlock()
		close(cur.done)
	}()
	cur.err = protect(fn)
	return cur.err
}

// protect exécute fn ; une panique (décodeur d'image sur un fichier corrompu…) devient une erreur. Sans cela,
// elle tuerait tout le processus (l'éditeur compris) depuis une tâche de Warm, et les appels groupés sur le
// même calcul recevraient une erreur nulle.
func protect(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w : %v", ErrPanic, r)
		}
	}()
	return fn()
}

// ErrPanic : traitement d'image interrompu par une panique (fichier corrompu, décodeur défaillant).
var ErrPanic = i18n.New("image illisible (erreur interne du décodeur)")

// BudgetBytes borne la mémoire estimée des redimensionnements simultanés
// (bitmap décodé + images réduites). Un calcul plus gros que le budget
// s'exécute seul. Une photo de 12 Mpx coûte de l'ordre de 60 Mo (estimation
// haute) : le plafond n'est atteint que par de très grandes images. C'est un
// plafond : le budget réel suit la mémoire disponible (voir budgetFor).
const BudgetBytes = 1280 << 20

type budget struct {
	mu    sync.Mutex
	cond  *sync.Cond
	limit int64
	used  int64
}

func newBudget(limit int64) *budget {
	b := &budget{limit: limit}
	b.cond = sync.NewCond(&b.mu)
	return b
}

var memBudget = newMemBudget()

// acquire attend qu'il reste n octets de budget (ou que plus rien ne tourne) ;
// la fonction renvoyée les rend.
func (b *budget) acquire(n int64) func() {
	b.mu.Lock()
	for b.used > 0 && b.used+n > b.limit {
		b.cond.Wait()
	}
	b.used += n
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		b.used -= n
		idle := b.used == 0
		b.mu.Unlock()
		b.cond.Broadcast()
		if idle {
			releaseSoon()
		}
	}
}

// releaseDelay : délai après le dernier calcul d'image avant de rendre la
// mémoire au système.
const releaseDelay = 2 * time.Second

var releaseTimer = struct {
	sync.Mutex
	t *time.Timer
}{}

// releaseSoon rend au système, peu après la fin des calculs, la mémoire des
// images décodées. Sans cela, le runtime la garde jusqu'au prochain GC, qui
// peut attendre deux minutes quand croquis serve ne fait plus rien : sur un
// téléphone, autant de mémoire prise au navigateur qui affiche l'éditeur.
// Un nouveau calcul repousse l'échéance (une seule libération par rafale).
func releaseSoon() {
	releaseTimer.Lock()
	defer releaseTimer.Unlock()
	if releaseTimer.t == nil {
		releaseTimer.t = time.AfterFunc(releaseDelay, func() {
			if memBudget.busy() {
				return // un calcul a repris : il rappellera releaseSoon en finissant
			}
			debug.FreeOSMemory()
		})
		return
	}
	releaseTimer.t.Reset(releaseDelay)
}

func (b *budget) busy() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.used > 0
}

// estimateCost estime la mémoire d'un calcul : décodage de la source
// (decodeBytesPerPixel) et les deux plus grandes images réduites (la cascade
// tient la précédente pendant qu'elle calcule la suivante). Le
// redimensionnement en flux (resample.go) n'ajoute que quelques lignes.
func estimateCost(src string, info srcInfo, order []*step) int64 {
	cost := int64(info.W) * int64(info.H) * decodeBytesPerPixel(src)
	for _, s := range order[:min(len(order), 2)] {
		if s.tw < info.W {
			cost += int64(s.tw) * int64(s.th) * 4
		}
	}
	return cost
}
