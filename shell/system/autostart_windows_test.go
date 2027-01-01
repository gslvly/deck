package system

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// 以前给每台服务器写的启动项要清掉，自己的和别的程序的不动。
func TestAutoStartSweep(t *testing.T) {
	const root = `Software\DeckWebSelfTest-sweep`
	a := &AutoStart{Root: root, Command: "x"}
	t.Cleanup(func() {
		for _, k := range []string{a.Run(), a.Approved(), root + `\Explorer\StartupApproved`, root + `\Explorer`, root} {
			_ = registry.DeleteKey(registry.CURRENT_USER, k)
		}
	})
	if err := a.Sweep(); err != nil {
		t.Fatal("一个启动项都没有也不算错", err)
	}
	if err := a.Set(true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{AutoStartName + "-ssh-h", AutoStartName + "-ssh-ssh%3A%2F%2Fme%40h%3A22", "Other"} {
		if err := SetString(a.Run(), name, "old"); err != nil {
			t.Fatal(err)
		}
	}
	if err := SetString(a.Approved(), AutoStartName+"-ssh-h", "x"); err != nil {
		t.Fatal(err)
	}
	if err := a.Sweep(); err != nil {
		t.Fatal(err)
	}
	if left := ReadTree(root); len(left) != 2 || left[`\Run:`+AutoStartName] == "" || left[`\Run:Other`] == "" {
		t.Fatal(left)
	}
}
