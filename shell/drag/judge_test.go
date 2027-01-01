package drag

import (
	"context"
	"errors"
	"testing"
)

func TestJudge(t *testing.T) {
	there := NewParcel("/a", nil, nil)
	there.Begin()
	hold := make(chan error)
	coming := NewParcel("/b", func(context.Context) error { return <-hold }, nil)
	coming.Begin()
	bad := NewParcel("/c", func(context.Context) error { return errors.New("断了") }, nil)
	bad.Begin()
	<-bad.done
	for _, c := range []struct {
		name                      string
		esc, held, home, accepted bool
		p                         *Parcel
		want                      dragStep
	}{
		{"按着", false, true, false, false, there, dragOn},
		{"按着，还在下载", false, true, false, true, coming, dragOn},
		{"回到自己窗口", false, true, true, true, there, dragReturn},
		{"按了 Esc", true, true, false, true, there, dragQuit},
		{"松手", false, false, false, true, there, dragLand},
		{"松手，那里不收", false, false, false, false, there, dragQuit},
		{"松手，还在下载", false, false, false, true, coming, dragWait},
		{"松手，还在下载，那里不收", false, false, false, false, coming, dragQuit},
		{"下载失败，不用等松手", false, true, false, true, bad, dragQuit},
	} {
		if got := judge(c.esc, c.held, c.home, c.accepted, c.p); got != c.want {
			t.Errorf("%s：%d，该是 %d", c.name, got, c.want)
		}
	}
	hold <- nil
	<-coming.done
	if judge(false, false, false, true, coming) != dragLand {
		t.Error("下载完了该放下")
	}
}
