// Package snowflake は Discord 形式の 64bit snowflake ID を生成する。
// ID は時刻ベースで単調増加し、文字列として扱う。
// 既存の noticord の ID(18 桁の乱数・小さな連番)とは衝突しない範囲に収まる。
package snowflake

import (
	"crypto/rand"
	"strconv"
	"sync"
	"time"
)

// discordEpoch は Discord が snowflake の基準にしている時刻(2015-01-01T00:00:00Z)。
const discordEpoch int64 = 1420070400000

// Generator は単一プロセス内で一意な snowflake を発行する。
// worker / process は 5bit ずつ、sequence は 12bit を使う。
type Generator struct {
	mu       sync.Mutex
	worker   uint64
	process  uint64
	lastMs   int64
	sequence uint64
	now      func() time.Time
}

// New はランダムな worker/process 値を持つ生成器を作る。
func New() *Generator {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand が使えない環境は想定しないが、その場合も固定値で動かす。
		b[0], b[1] = 1, 1
	}
	return &Generator{
		worker:  uint64(b[0]) & 0x1f,
		process: uint64(b[1]) & 0x1f,
		now:     time.Now,
	}
}

var defaultGenerator = New()

// Next は現在時刻で snowflake を1つ生成する。
func Next() string {
	return defaultGenerator.Next()
}

// NextAt は指定時刻を基準に snowflake を生成する(テスト用)。
func (g *Generator) NextAt(t time.Time) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	ms := t.UnixMilli()
	if ms < discordEpoch {
		ms = discordEpoch
	}
	if ms <= g.lastMs {
		if ms < g.lastMs {
			ms = g.lastMs
		}
		g.sequence++
		if g.sequence > 0xfff {
			g.sequence = 0
			ms++
		}
	} else {
		g.sequence = 0
	}
	g.lastMs = ms
	id := (uint64(ms-discordEpoch) << 22) |
		((g.worker & 0x1f) << 17) |
		((g.process & 0x1f) << 12) |
		(g.sequence & 0xfff)
	return strconv.FormatUint(id, 10)
}

// Next は現在時刻で snowflake を生成する。
func (g *Generator) Next() string {
	if g.now == nil {
		return g.NextAt(time.Now())
	}
	return g.NextAt(g.now())
}

// Time は snowflake 文字列から生成時刻を取り出す。
func Time(id string) (time.Time, error) {
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	ms := int64(n>>22) + discordEpoch
	return time.UnixMilli(ms).UTC(), nil
}
