package adb

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// createFakeADB installs a lightweight fake adb binary that logs invocations to logPath.
// Scenario controls the broadcast behavior: "broadcast_success" -> succeeds; otherwise triggers fallback.
func createFakeADB(t *testing.T, scenario string) (cleanup func(), logPath string) {
	t.Helper()

	tmpDir := t.TempDir()
	logPath = filepath.Join(tmpDir, "adb.log")
	scriptPath := filepath.Join(tmpDir, "adb")

	script := `#!/bin/sh
log="$ADB_TEST_LOG"
scenario="$ADB_SCENARIO"
echo "$@" >> "$log"

# Drop device selector to simplify matching
if [ "$1" = "-s" ]; then
  shift; shift
fi

if [ "$1" = "shell" ] && [ "$2" = "settings" ] && [ "$3" = "get" ] && [ "$4" = "secure" ] && [ "$5" = "default_input_method" ]; then
  if [ "$scenario" = "already_adb_keyboard" ]; then
    echo "com.android.adbkeyboard/.AdbIME"
  else
    echo "com.android.inputmethod.latin/.LatinIME"
  fi
  exit 0
fi

if [ "$1" = "shell" ] && [ "$2" = "ime" ] && [ "$3" = "set" ]; then
  exit 0
fi

if [ "$1" = "shell" ] && [ "$2" = "am" ] && [ "$3" = "broadcast" ] && [ "$4" = "-a" ] && [ "$5" = "ADB_INPUT_B64" ]; then
  if [ "$scenario" = "broadcast_success" ] || [ "$scenario" = "already_adb_keyboard" ]; then
    echo "Broadcast completed: 1 receivers"
    exit 0
  fi
  echo "Broadcast completed: result=-1"
  exit 0
fi

if [ "$1" = "shell" ] && [ "$2" = "sh" ] && [ "$3" = "-c" ]; then
  echo "input text fallback"
  exit 0
fi

echo "unhandled adb call: $@" 1>&2
exit 1
`

	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake adb: %v", err)
	}

	origPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", tmpDir+string(os.PathListSeparator)+origPath); err != nil {
		t.Fatalf("set PATH: %v", err)
	}
	if err := os.Setenv("ADB_TEST_LOG", logPath); err != nil {
		t.Fatalf("set ADB_TEST_LOG: %v", err)
	}
	if err := os.Setenv("ADB_SCENARIO", scenario); err != nil {
		t.Fatalf("set ADB_SCENARIO: %v", err)
	}

	return func() {
		_ = os.Setenv("PATH", origPath)
	}, logPath
}

func readLogLines(t *testing.T, logPath string) []string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return []string{}
	}
	return lines
}

func TestTypeTextUsesADBKeyboardWhenAvailable(t *testing.T) {
	cleanup, logPath := createFakeADB(t, "broadcast_success")
	defer cleanup()
	defer GetIMEManager().Cleanup()

	text := "hello world"
	if err := TypeText(text, "VEG0220618008047"); err != nil {
		t.Fatalf("TypeText returned error: %v", err)
	}

	lines := readLogLines(t, logPath)
	if len(lines) != 3 {
		t.Fatalf("expected 3 adb calls (check + set + broadcast), got %d: %v", len(lines), lines)
	}

	if !strings.Contains(lines[0], "settings get secure default_input_method") {
		t.Errorf("expected settings get in first call, got: %s", lines[0])
	}

	if !strings.Contains(lines[1], "ime set com.android.adbkeyboard/.AdbIME") {
		t.Errorf("expected ime set in second call, got: %s", lines[1])
	}

	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	if !strings.Contains(lines[2], "shell am broadcast -a ADB_INPUT_B64 --es msg "+encoded) {
		t.Fatalf("broadcast call missing expected args, got: %s", lines[2])
	}
	if strings.Contains(lines[2], "input text") {
		t.Fatalf("fallback input text should not be used when broadcast succeeds")
	}
}

func TestTypeTextFallsBackWhenBroadcastUnavailable(t *testing.T) {
	cleanup, logPath := createFakeADB(t, "broadcast_no_target")
	defer cleanup()
	defer GetIMEManager().Cleanup()

	text := "hi bob's phone"
	if err := TypeText(text, "VEG0220618008047"); err != nil {
		t.Fatalf("TypeText returned error: %v", err)
	}

	lines := readLogLines(t, logPath)
	if len(lines) != 4 {
		t.Fatalf("expected 4 adb calls (check + set + broadcast + fallback), got %d: %v", len(lines), lines)
	}

	if !strings.Contains(lines[0], "settings get") {
		t.Errorf("expected settings get, got: %s", lines[0])
	}
	if !strings.Contains(lines[1], "ime set") {
		t.Errorf("expected ime set, got: %s", lines[1])
	}

	if !strings.Contains(lines[2], "shell am broadcast -a ADB_INPUT_B64 --es msg") {
		t.Fatalf("third call should be broadcast, got: %s", lines[2])
	}
	if !strings.Contains(lines[3], "shell sh -c") || !strings.Contains(lines[3], "input text") {
		t.Fatalf("fourth call should be input text fallback, got: %s", lines[3])
	}
	if !strings.Contains(lines[3], "%s") {
		t.Fatalf("spaces should be converted to %%s in fallback call, got: %s", lines[3])
	}
	if !strings.Contains(lines[3], "'\"'\"'") {
		t.Fatalf("single quotes should be escaped for shell, got: %s", lines[3])
	}
}
