package bridge

import (
	"testing"
)

func TestSpeechTextStripsMarkdownAndBrackets(t *testing.T) {
	in := "У самурая кираса **доу**, юбка __кусазури__ и `катана` <[1000]>."
	got := speechText(in)
	want := "У самурая кираса доу, юбка кусазури и катана."
	if got != want {
		t.Fatalf("speechText=%q, want %q", got, want)
	}
}
