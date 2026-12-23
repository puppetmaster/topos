// Package qr encode un texte en code QR (mode octets, correction d'erreurs M,
// versions 1 à 10 : jusqu'à 213 octets), sans dépendance. Le résultat est une
// matrice de modules, dessinée en vectoriel par le rendu PDF. Algorithme et
// tables de la norme ISO/IEC 18004.
package qr

import (
	"github.com/puppetmaster/topos/internal/i18n"
)

// MaxBytes : longueur maximale du texte (version 10, niveau M).
const MaxBytes = 213

const maxVersion = 10

// Par version (1 à 10), niveau M : octets de correction par bloc et nombre de blocs.
var (
	eccPerBlock = [...]int{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26}
	numBlocks   = [...]int{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5}
)

// Encode renvoie la matrice (true = module sombre) du code QR de text. La zone
// de silence (4 modules) n'est pas incluse.
func Encode(text string) ([][]bool, error) {
	data := []byte(text)
	if len(data) == 0 {
		return nil, i18n.New("qr : texte vide")
	}
	ver := 0
	for v := 1; v <= maxVersion; v++ {
		cc := 8
		if v >= 10 {
			cc = 16
		}
		if 4+cc+8*len(data) <= dataCodewords(v)*8 {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, i18n.Errorf("qr : texte trop long (%d octets, %d au plus)", len(data), MaxBytes)
	}
	cw := interleave(ver, dataBits(ver, data))

	size := ver*4 + 17
	m := newMatrix(size)
	m.drawFunctions(ver)
	m.place(cw)
	best, bestPen := 0, -1
	for mask := 0; mask < 8; mask++ {
		m.applyMask(mask)
		m.drawFormat(mask)
		if p := m.penalty(); bestPen < 0 || p < bestPen {
			best, bestPen = mask, p
		}
		m.applyMask(mask) // le masque est son propre inverse
	}
	m.applyMask(best)
	m.drawFormat(best)
	return m.mod, nil
}

// rawModules : modules disponibles pour les données et la correction.
func rawModules(ver int) int {
	n := (16*ver+128)*ver + 64
	if ver >= 2 {
		na := ver/7 + 2
		n -= (25*na-10)*na - 55
		if ver >= 7 {
			n -= 36
		}
	}
	return n
}

func dataCodewords(ver int) int {
	return rawModules(ver)/8 - eccPerBlock[ver]*numBlocks[ver]
}

// dataBits : en-tête (mode octets), longueur, données, terminateur et remplissage.
func dataBits(ver int, data []byte) []byte {
	var bits []bool
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	put(0b0100, 4)
	if ver >= 10 {
		put(len(data), 16)
	} else {
		put(len(data), 8)
	}
	for _, b := range data {
		put(int(b), 8)
	}
	capBits := dataCodewords(ver) * 8
	for n := 0; n < 4 && len(bits) < capBits; n++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	out := make([]byte, len(bits)/8, dataCodewords(ver))
	for i, b := range bits {
		if b {
			out[i/8] |= 1 << (7 - i%8)
		}
	}
	for pad := byte(0xEC); len(out) < dataCodewords(ver); pad ^= 0xEC ^ 0x11 {
		out = append(out, pad)
	}
	return out
}

// interleave découpe en blocs, ajoute la correction Reed-Solomon et entrelace.
func interleave(ver int, data []byte) []byte {
	nb, ecc := numBlocks[ver], eccPerBlock[ver]
	raw := rawModules(ver) / 8
	short := nb - raw%nb
	shortLen := raw / nb
	gen := rsGenerator(ecc)
	blocks := make([][]byte, nb)
	k := 0
	for i := range blocks {
		n := shortLen - ecc
		if i >= short {
			n++
		}
		d := data[k : k+n]
		k += n
		blk := append([]byte{}, d...)
		if i < short {
			blk = append(blk, 0) // octet fictif des blocs courts, sauté à l'entrelacement
		}
		blocks[i] = append(blk, rsRemainder(d, gen)...)
	}
	var out []byte
	for i := 0; i < len(blocks[len(blocks)-1]); i++ {
		for j, b := range blocks {
			// les blocs courts n'ont pas d'octet de données à cette position
			if i != shortLen-ecc || j >= short {
				out = append(out, b[i])
			}
		}
	}
	return out
}

func gfMul(x, y byte) byte {
	var z int
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x11D
		z ^= int(y>>i&1) * int(x)
	}
	return byte(z)
}

func rsGenerator(deg int) []byte {
	c := make([]byte, deg)
	c[deg-1] = 1
	root := byte(1)
	for i := 0; i < deg; i++ {
		for j := range c {
			c[j] = gfMul(c[j], root)
			if j+1 < deg {
				c[j] ^= c[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return c
}

func rsRemainder(data, gen []byte) []byte {
	r := make([]byte, len(gen))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i, g := range gen {
			r[i] ^= gfMul(g, f)
		}
	}
	return r
}

type matrix struct {
	size int
	mod  [][]bool
	fn   [][]bool // modules de fonction (hors zone de données)
}

func newMatrix(size int) *matrix {
	m := &matrix{size: size, mod: make([][]bool, size), fn: make([][]bool, size)}
	for i := range m.mod {
		m.mod[i] = make([]bool, size)
		m.fn[i] = make([]bool, size)
	}
	return m
}

func (m *matrix) setFn(x, y int, dark bool) {
	if x >= 0 && y >= 0 && x < m.size && y < m.size {
		m.mod[y][x], m.fn[y][x] = dark, true
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func (m *matrix) drawFunctions(ver int) {
	for i := 0; i < m.size; i++ { // motifs de synchronisation
		m.setFn(6, i, i%2 == 0)
		m.setFn(i, 6, i%2 == 0)
	}
	finder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				d := max(abs(dx), abs(dy))
				m.setFn(cx+dx, cy+dy, d != 2 && d != 4)
			}
		}
	}
	finder(3, 3)
	finder(m.size-4, 3)
	finder(3, m.size-4)
	pos := alignPositions(ver, m.size)
	for i, px := range pos {
		for j, py := range pos {
			if (i == 0 && j == 0) || (i == 0 && j == len(pos)-1) || (i == len(pos)-1 && j == 0) {
				continue // recouvrirait un motif de repérage
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					m.setFn(px+dx, py+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	m.drawFormat(0) // réserve la zone
	if ver >= 7 {
		rem := ver
		for i := 0; i < 12; i++ {
			rem = rem<<1 ^ (rem>>11)*0x1F25
		}
		bits := ver<<12 | rem
		for i := 0; i < 18; i++ {
			d := bits>>i&1 == 1
			a, b := m.size-11+i%3, i/3
			m.setFn(a, b, d)
			m.setFn(b, a, d)
		}
	}
}

func alignPositions(ver, size int) []int {
	if ver == 1 {
		return nil
	}
	n := ver/7 + 2
	step := (ver*8 + n*3 + 5) / (n*4 - 4) * 2
	if ver == 32 {
		step = 26
	}
	p := make([]int, n)
	p[0] = 6
	for i, pos := n-1, size-7; i >= 1; i, pos = i-1, pos-step {
		p[i] = pos
	}
	return p
}

// drawFormat écrit les 15 bits de format (niveau M = 00, puis le masque).
func (m *matrix) drawFormat(mask int) {
	rem := mask
	for i := 0; i < 10; i++ {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	bits := (mask<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return bits>>i&1 == 1 }
	for i := 0; i <= 5; i++ {
		m.setFn(8, i, bit(i))
	}
	m.setFn(8, 7, bit(6))
	m.setFn(8, 8, bit(7))
	m.setFn(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		m.setFn(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		m.setFn(m.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		m.setFn(8, m.size-15+i, bit(i))
	}
	m.setFn(8, m.size-8, true)
}

// place dispose les codewords en zigzag par colonnes de deux modules.
func (m *matrix) place(cw []byte) {
	i := 0
	for right := m.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < m.size; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = m.size - 1 - vert
				}
				if !m.fn[y][x] && i < len(cw)*8 {
					m.mod[y][x] = cw[i>>3]>>(7-i&7)&1 == 1
					i++
				}
			}
		}
	}
}

func (m *matrix) applyMask(mask int) {
	for y := 0; y < m.size; y++ {
		for x := 0; x < m.size; x++ {
			var inv bool
			switch mask {
			case 0:
				inv = (x+y)%2 == 0
			case 1:
				inv = y%2 == 0
			case 2:
				inv = x%3 == 0
			case 3:
				inv = (x+y)%3 == 0
			case 4:
				inv = (x/3+y/2)%2 == 0
			case 5:
				inv = x*y%2+x*y%3 == 0
			case 6:
				inv = (x*y%2+x*y%3)%2 == 0
			default:
				inv = ((x+y)%2+x*y%3)%2 == 0
			}
			if inv && !m.fn[y][x] {
				m.mod[y][x] = !m.mod[y][x]
			}
		}
	}
}

// penalty : score de la norme (séries, blocs 2×2, motifs de repérage, équilibre).
func (m *matrix) penalty() int {
	n, p := m.size, 0
	line := func(get func(i int) bool) {
		run := 1
		for i := 1; i < n; i++ {
			if get(i) == get(i-1) {
				run++
				continue
			}
			if run >= 5 {
				p += run - 2
			}
			run = 1
		}
		if run >= 5 {
			p += run - 2
		}
		pat := [...]bool{true, false, true, true, true, false, true}
		for i := 0; i+7 <= n; i++ {
			ok := true
			for k := range pat {
				if get(i+k) != pat[k] {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			light := func(a, b int) bool {
				for k := a; k < b; k++ {
					if k >= 0 && k < n && get(k) {
						return false
					}
				}
				return true
			}
			if light(i-4, i) || light(i+7, i+11) {
				p += 40
			}
		}
	}
	for y := 0; y < n; y++ {
		line(func(i int) bool { return m.mod[y][i] })
		line(func(i int) bool { return m.mod[i][y] })
	}
	dark := 0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if m.mod[y][x] {
				dark++
			}
			if x+1 < n && y+1 < n && m.mod[y][x] == m.mod[y][x+1] && m.mod[y][x] == m.mod[y+1][x] && m.mod[y][x] == m.mod[y+1][x+1] {
				p += 3
			}
		}
	}
	total := n * n
	k := (abs(dark*20-total*10) + total - 1) / total
	return p + (k-1)*10
}
