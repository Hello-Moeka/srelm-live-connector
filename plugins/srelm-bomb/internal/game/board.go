package game

import (
	"crypto/rand"
	"encoding/binary"
	"math"
	mrand "math/rand"
)

type coord struct {
	row int
	col int
}

func newCryptoRand() *mrand.Rand {
	var seedBytes [8]byte
	var seed int64
	if _, err := rand.Read(seedBytes[:]); err == nil {
		seed = int64(binary.LittleEndian.Uint64(seedBytes[:]))
	} else {
		seed = 1
	}
	return mrand.New(mrand.NewSource(seed))
}

func computeGridSize(total int) (rows, cols int) {
	if total <= 0 {
		return 0, 0
	}
	cols = int(math.Ceil(math.Sqrt(float64(total))))
	rows = (total + cols - 1) / cols
	return rows, cols
}

func generateSpiralCoords(rows, cols int) []coord {
	out := make([]coord, 0, rows*cols)
	top, bottom := 0, rows-1
	left, right := 0, cols-1
	for top <= bottom && left <= right {
		for c := left; c <= right; c++ {
			out = append(out, coord{row: top, col: c})
		}
		top++
		for r := top; r <= bottom; r++ {
			out = append(out, coord{row: r, col: right})
		}
		right--
		if top <= bottom {
			for c := right; c >= left; c-- {
				out = append(out, coord{row: bottom, col: c})
			}
			bottom--
		}
		if left <= right {
			for r := bottom; r >= top; r-- {
				out = append(out, coord{row: r, col: left})
			}
			left++
		}
	}
	return out
}

func generateSnakeCoords(rows, cols int) []coord {
	out := make([]coord, 0, rows*cols)
	for r := 0; r < rows; r++ {
		if r%2 == 0 {
			for c := 0; c < cols; c++ {
				out = append(out, coord{row: r, col: c})
			}
		} else {
			for c := cols - 1; c >= 0; c-- {
				out = append(out, coord{row: r, col: c})
			}
		}
	}
	return out
}

func generateRowMajorCoords(rows, cols int) []coord {
	out := make([]coord, 0, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			out = append(out, coord{row: r, col: c})
		}
	}
	return out
}

func buildBoard(s Settings, rng *mrand.Rand) (rows, cols int, cells []Cell, bombs map[int]bool) {
	total := s.MaxNumber - s.MinNumber + 1
	if total < MinBoardSize {
		total = MinBoardSize
	}
	rows, cols = computeGridSize(total)

	var path []coord
	switch s.Mode {
	case ModeSpiral:
		path = generateSpiralCoords(rows, cols)
	case ModeSnake:
		path = generateSnakeCoords(rows, cols)
	default:
		path = generateRowMajorCoords(rows, cols)
	}
	if len(path) > total {
		path = path[:total]
	}

	numbers := make([]int, total)
	for i := 0; i < total; i++ {
		numbers[i] = s.MinNumber + i
	}
	if s.ShuffleNumbers {
		rng.Shuffle(len(numbers), func(i, j int) {
			numbers[i], numbers[j] = numbers[j], numbers[i]
		})
	}

	// Build row-major grid cells where path order is assigned cleanly.
	cellGrid := make(map[coord]Cell, total)
	for i, pos := range path {
		cellGrid[pos] = Cell{
			Number:     numbers[i],
			Row:        pos.row,
			Col:        pos.col,
			OrderIndex: i,
			RadarDist:  -1,
		}
	}
	cells = make([]Cell, 0, total)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if cell, ok := cellGrid[coord{row: r, col: c}]; ok {
				cells = append(cells, cell)
			}
		}
	}

	// Pick unique bomb cell numbers.
	bombCount := s.BombCount
	if bombCount < MinBombs {
		bombCount = MinBombs
	}
	if bombCount >= len(cells) {
		bombCount = 1
	}
	perm := rng.Perm(len(cells))
	bombs = make(map[int]bool, bombCount)
	for i := 0; i < bombCount; i++ {
		bombs[cells[perm[i]].Number] = true
	}
	return rows, cols, cells, bombs
}

func chebyshevDist(r1, c1, r2, c2 int) int {
	dr := r1 - r2
	if dr < 0 {
		dr = -dr
	}
	dc := c1 - c2
	if dc < 0 {
		dc = -dc
	}
	if dr > dc {
		return dr
	}
	return dc
}

func radarHeatLevel(dist int) string {
	switch {
	case dist <= 1:
		return "hot"
	case dist == 2:
		return "warm"
	case dist <= 4:
		return "cool"
	default:
		return "cold"
	}
}
