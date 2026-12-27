package ui

import (
	"strings"
	"testing"

	"github.com/hung-eggie-do-covergo/tldp/internal/test"
)

func TestThePictureChangesWithoutAGap(t *testing.T) {
	var term Terminal
	one, two := Picture{PNG: strings.Repeat("x", 5000), Rows: 3, Cols: 9}, Picture{PNG: "x", Rows: 3, Cols: 9}
	first := term.replace(one)
	test.Has(t, first, "\033[1;1H\033_Ga=T,f=100,i=2,c=9,r=3,C=1,q=2,m=1;", "\033_Gm=0;")
	test.Equal(t, term.replace(one), "")
	then := term.replace(two)
	test.Equal(t, strings.Index(then, "a=T,f=100,i=1") < strings.Index(then, "a=d,d=I,i=2"), true)
	test.Equal(t, term.replace(Picture{}), "\033_Ga=d,d=I,i=1,q=2\033\\")
	test.Equal(t, term.replace(Picture{}), "")
}
