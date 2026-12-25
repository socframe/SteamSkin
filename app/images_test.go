package main

import "testing"

func TestGifLimits(t *testing.T) {
	gif := func(n int) []byte { return append([]byte("GIF89a"), make([]byte, n-6)...) }
	if err := checkImage("client", gif(9<<20)); err != nil {
		t.Fatal("гифка 9 МБ должна подходить для фона клиента:", err)
	}
	if err := checkImage("client", gif(11<<20)); err == nil {
		t.Fatal("11 МБ должно отклоняться")
	}
	if err := checkImage("background", gif(8<<20)); err == nil {
		t.Fatal("фон профиля больше 7 МБ должен отклоняться")
	}
	if err := checkImage("background", gif(6<<20)); err != nil {
		t.Fatal(err)
	}
}
