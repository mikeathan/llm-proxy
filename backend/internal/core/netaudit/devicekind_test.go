package netaudit

import "testing"

func TestDeviceKindOf(t *testing.T) {
	cases := map[string]struct {
		evidence KindEvidence
		want     DeviceKind
	}{
		"the router, whatever it is called":            {KindEvidence{Gateway: true, Name: "Living room TV"}, KindRouter},
		"your name for it":                             {KindEvidence{Name: "Mum's iPhone"}, KindPhone},
		"a tablet by its model name":                   {KindEvidence{Name: "HONOR-Pad-X8a-11"}, KindPhone},
		"a phone by its model name":                    {KindEvidence{Name: "s24 plus - kitchen"}, KindPhone},
		"a tab is not always a tablet":                 {KindEvidence{Name: "Tab closer"}, ""},
		"your name beats the maker":                    {KindEvidence{Name: "Hall camera", Class: ClassEvidence{Vendor: "Espressif Inc."}}, KindCamera},
		"the longer words first":                       {KindEvidence{Name: "Apple TV"}, KindTV},
		"a word has to be the whole word":              {KindEvidence{Name: "Macbeth scripts"}, ""},
		"what it announces":                            {KindEvidence{Class: ClassEvidence{Services: []string{"_ipp._tcp"}}}, KindPrinter},
		"its maker":                                    {KindEvidence{Class: ClassEvidence{Vendor: "Roku, Inc"}}, KindTV},
		"a maker that only builds consoles":            {KindEvidence{Class: ClassEvidence{Vendor: "Nintendo Co.,Ltd"}}, KindConsole},
		"a maker of many kinds of device says nothing": {KindEvidence{Class: ClassEvidence{Vendor: "Samsung Electronics Co.,Ltd"}}, ""},
		"nothing known":                                {KindEvidence{}, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := DeviceKindOf(c.evidence); got != c.want {
				t.Errorf("kind = %q, want %q", got, c.want)
			}
		})
	}
}
