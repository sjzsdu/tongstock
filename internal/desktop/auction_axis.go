package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The auction chart's time axis: the clock the prints were made at, laid
// along the plot by the time they happened. The pause between the opening
// auction and the closing one is left out and marked as a break, so that
// the gap reads as a gap and not as a stretch of time.
const (
	// auctionSessionGap is how long a pause between two prints may be
	// before the auction is taken to have ended and another to have begun.
	auctionSessionGap = 600
	// auctionBreakWidth is the room the break between two sessions takes
	// along the plot, as a fraction of it. It is wide enough for the two
	// times that stand at its ends not to touch.
	auctionBreakWidth = 0.05
	// auctionMargin is the room the axis keeps at its ends, so that the
	// first and the last time are read whole.
	auctionMargin = 0.015
	// auctionSessionTicks is how many times a session is marked at most.
	auctionSessionTicks = 5
	// auctionTickGap is how close two times of the axis may stand, as a
	// fraction of the plot, before one of them is left out.
	auctionTickGap = 0.004
)

// auctionTickSteps are the steps between the times of a session, from the
// finest to the coarsest; the finest that keeps them few enough to be read
// is the one used.
var auctionTickSteps = []int{15, 30, 60, 120, 300, 600, 900, 1800}

// auctionSession is one stretch of the prints: the opening call auction, or
// the closing one, each on its own clock.
type auctionSession struct {
	first, last int     // the prints of the session, in the order they came
	start, end  int     // its first and its last print, in seconds since midnight
	x0, x1      float32 // where the session stands along the plot
}

// auctionAxis is the time axis of the auction chart: the sessions along it,
// where each print stands, and where the breaks between the sessions are.
type auctionAxis struct {
	sessions []auctionSession
	xs       []float32 // where each print stands, NaN where it has no time
	owner    []int     // the session each print belongs to, -1 for none
	breaks   []float32 // where the breaks between the sessions stand
}

// newAuctionAxis lays the prints along a time axis: the sessions they
// belong to, the room each takes by the length it lasted, and the break
// between two of them.
func newAuctionAxis(rows []AuctionRow) auctionAxis {
	ax := auctionAxis{
		xs:    make([]float32, len(rows)),
		owner: make([]int, len(rows)),
	}
	for i := range ax.xs {
		ax.xs[i] = float32(math.NaN())
		ax.owner[i] = -1
	}
	secs := make([]int, len(rows))
	for i := range secs {
		secs[i] = -1
	}
	for i, row := range rows {
		if sec, ok := auctionSecond(row.Time); ok {
			secs[i] = sec
		}
	}
	for i := range rows {
		if secs[i] < 0 {
			continue
		}
		// A print belongs to the session of the one before it, unless the
		// auction paused for longer than a session may pause.
		if i > 0 && secs[i-1] >= 0 && secs[i] >= secs[i-1] && secs[i]-secs[i-1] <= auctionSessionGap {
			s := &ax.sessions[len(ax.sessions)-1]
			s.last = i
			s.end = secs[i]
			ax.owner[i] = len(ax.sessions) - 1
			continue
		}
		ax.sessions = append(ax.sessions, auctionSession{first: i, last: i, start: secs[i], end: secs[i]})
		ax.owner[i] = len(ax.sessions) - 1
	}
	// The room: every session takes a share by the length it lasted, the
	// breaks between them take a little, and the ends keep a margin.
	total := 0
	for _, s := range ax.sessions {
		total += max(s.end-s.start, 1)
	}
	usable := float32(1) - 2*auctionMargin - float32(max(len(ax.sessions)-1, 0))*auctionBreakWidth
	x := float32(auctionMargin)
	for i := range ax.sessions {
		s := &ax.sessions[i]
		w := usable * float32(max(s.end-s.start, 1)) / float32(max(total, 1))
		s.x0, s.x1 = x, x+w
		x = s.x1 + auctionBreakWidth
	}
	for _, s := range ax.sessions {
		d := float32(max(s.end-s.start, 1))
		for i := s.first; i <= s.last; i++ {
			if secs[i] < 0 {
				continue
			}
			ax.xs[i] = s.x0 + float32(secs[i]-s.start)/d*(s.x1-s.x0)
		}
	}
	for i := 0; i+1 < len(ax.sessions); i++ {
		ax.breaks = append(ax.breaks, (ax.sessions[i].x1+ax.sessions[i+1].x0)/2)
	}
	return ax
}

// ticks are the times along the bottom of the auction chart: the clock of
// every session, every few minutes, and not the time of every print.
func (ax auctionAxis) ticks() []chart.Tick {
	out := make([]chart.Tick, 0, len(ax.sessions)*auctionSessionTicks)
	for _, s := range ax.sessions {
		out = append(out, s.ticks()...)
	}
	return out
}

// ticks are the times of one session along the bottom: its first and its
// last, and every step between them.
func (s auctionSession) ticks() []chart.Tick {
	step := auctionTickStep(s.end - s.start)
	out := make([]chart.Tick, 0, auctionSessionTicks+1)
	add := func(sec int) {
		t := s.tick(sec, step)
		if len(out) > 0 && t.At-out[len(out)-1].At < auctionTickGap {
			return
		}
		out = append(out, t)
	}
	for sec := s.start; sec <= s.end; sec += step {
		add(sec)
	}
	add(s.end)
	return out
}

// tick is one time of a session along the bottom, and where it stands.
func (s auctionSession) tick(sec, step int) chart.Tick {
	sec = min(max(sec, s.start), s.end)
	d := float32(max(s.end-s.start, 1))
	at := s.x0 + float32(sec-s.start)/d*(s.x1-s.x0)
	return chart.Tick{At: at, Value: float64(sec), Label: auctionClockLabel(sec, step)}
}

// name is the auction a session is: the opening one, or the closing one.
func (s auctionSession) name() string {
	switch {
	case s.start < 9*3600+30*60:
		return "开盘竞价"
	case s.start >= 14*3600+55*60:
		return "收盘竞价"
	}
	return "集合竞价"
}

// line is the price line of the auction: the prints of every session, with
// a break between two of them, so that the line does not join the opening
// auction to the closing one.
func (ax auctionAxis) line(rows []AuctionRow, y chart.Linear) ([]float32, []float32) {
	xs := make([]float32, 0, len(rows)+len(ax.sessions))
	ys := make([]float32, 0, len(rows)+len(ax.sessions))
	for i, row := range rows {
		if i > 0 && ax.owner[i] != ax.owner[i-1] {
			xs = append(xs, float32(math.NaN()))
			ys = append(ys, float32(math.NaN()))
		}
		xs = append(xs, ax.xs[i])
		if math.IsNaN(float64(ax.xs[i])) {
			ys = append(ys, float32(math.NaN()))
			continue
		}
		ys = append(ys, y.At(row.Price))
	}
	return xs, ys
}

// barWidth is the room the volume of a print takes along the plot: the
// nearer of its two neighbours, so that the bars of a dense auction do not
// blob into one another.
func (ax auctionAxis) barWidth(i int, plotW float32) float32 {
	w := float32(math.NaN())
	if i > 0 && ax.owner[i-1] == ax.owner[i] {
		w = ax.xs[i] - ax.xs[i-1]
	}
	if i+1 < len(ax.xs) && ax.owner[i+1] == ax.owner[i] {
		d := ax.xs[i+1] - ax.xs[i]
		if math.IsNaN(float64(w)) || d < w {
			w = d
		}
	}
	if math.IsNaN(float64(w)) {
		return 2
	}
	return max(1, min(w*plotW*0.6, 10))
}

// auctionSecond is the time of a print as seconds since midnight.
func auctionSecond(t string) (int, bool) {
	parts := strings.Split(t, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	nums := make([]int, 3)
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return 0, false
		}
		nums[i] = v
	}
	if nums[1] > 59 || nums[2] > 59 {
		return 0, false
	}
	return nums[0]*3600 + nums[1]*60 + nums[2], true
}

// auctionTickStep is how far apart the times of a session are marked: the
// finest step that still keeps them few enough to be read.
func auctionTickStep(d int) int {
	for _, step := range auctionTickSteps {
		if (d+step-1)/step <= auctionSessionTicks {
			return step
		}
	}
	return auctionTickSteps[len(auctionTickSteps)-1]
}

// auctionClockLabel is a time of the auction as the axis labels it: the
// clock and the minute, or the second as well when the times are close.
func auctionClockLabel(sec, step int) string {
	if step < 60 {
		return fmt.Sprintf("%02d:%02d:%02d", sec/3600, sec%3600/60, sec%60)
	}
	m := (sec + 30) / 60
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

// auctionSessionCaption names the sessions under the chart: which auction
// each stretch of it is, and the hours it ran.
func auctionSessionCaption(ax auctionAxis) {
	if len(ax.sessions) == 0 {
		return
	}
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space16), style.Align(style.Center),
	)).Children(func() {
		for _, s := range ax.sessions {
			ui.Text(fmt.Sprintf("%s %s–%s",
				s.name(),
				auctionClockLabel(s.start, 60),
				auctionClockLabel(s.end, 60),
			)).Style(shellMutedText)
		}
	})
}
