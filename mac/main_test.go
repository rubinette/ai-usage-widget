package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestResolveWidgetDir(t *testing.T) {
	home := "/Users/tester"
	t.Setenv("USAGE_WIDGET_DIR", "")
	_ = os.Unsetenv("USAGE_WIDGET_DIR")
	if got := resolveWidgetDir(home); got != filepath.Join(home, "Library/Mobile Documents/iCloud~dk~simonbs~Scriptable/Documents") {
		t.Errorf("default widget dir = %q", got)
	}

	t.Setenv("USAGE_WIDGET_DIR", "~")
	if got := resolveWidgetDir(home); got != home {
		t.Errorf("~ widget dir = %q", got)
	}
	t.Setenv("USAGE_WIDGET_DIR", "~/tmp/widget")
	if got := resolveWidgetDir(home); got != "/Users/tester/tmp/widget" {
		t.Errorf("~/tmp/widget dir = %q", got)
	}
	t.Setenv("USAGE_WIDGET_DIR", "/tmp/custom-widget")
	if got := resolveWidgetDir(home); got != "/tmp/custom-widget" {
		t.Errorf("custom widget dir = %q", got)
	}
}

func TestExportEnvParsing(t *testing.T) {
	t.Setenv("USAGE_WIDGET_DIR", "/tmp/wdir")
	t.Setenv("USAGE_WIDGET_PRICE_FETCH", "0")
	t.Setenv("USAGE_WIDGET_PAGE_SCRIPTS", "0")
	t.Setenv("USAGE_WIDGET_SKIP_PAGES", "Codex,Antigravity 費用")
	t.Setenv("USAGE_DAYS", "45")

	e, err := exportEnv()
	if err != nil {
		t.Fatal(err)
	}
	if e.widget != "/tmp/wdir" || e.fetchPrices || e.pageScripts || e.days != 45 || !reflect.DeepEqual(e.skipPages, []string{"Codex", "Antigravity 費用"}) {
		t.Fatalf("unexpected exportEnv: %+v", e)
	}

	t.Setenv("USAGE_DAYS", "not-a-number")
	if _, err := exportEnv(); err == nil {
		t.Fatal("expected error for invalid USAGE_DAYS")
	}
}
