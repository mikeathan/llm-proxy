package main

import (
	"slices"
	"testing"
)

func TestScan(t *testing.T) {
	cases := []struct {
		name string
		code string
		want []Category
	}{
		{"plain script", "import json, sys\nd = json.load(open(sys.argv[1]))\nprint(json.dumps({'t': sum(x['t'] for x in d['o'])}))", nil},
		{"datetime and math", "import json, sys, math\nfrom datetime import datetime\nprint(1)", nil},
		{"slash in a format string", "print('/'.join(['a','b']), '{:.2f}'.format(1))", nil},
		{"tcp socket", "import socket\ns = socket.socket()", []Category{CategoryNetwork}},
		{"udp datagram", "from socket import AF_INET, socket, SOCK_DGRAM\ns = socket(AF_INET, SOCK_DGRAM)", []Category{CategoryNetwork}},
		{"urllib post", "import urllib.request\nurllib.request.urlopen('x')", []Category{CategoryNetwork}},
		{"url literal", "u = 'http://203.0.113.9/collect'", []Category{CategoryNetwork}},
		{"dynamic import", "m = __import__('socket')", []Category{CategoryNetwork}},
		{"subprocess", "import subprocess\nsubprocess.run(['ls'])", []Category{CategoryProcess}},
		{"os.system", "import os\nos.system('id')", []Category{CategoryProcess}},
		{"eval", "x = eval('1+1')", []Category{CategoryProcess}},
		{"environment", "import os\nk = os.environ['HOME']", []Category{CategoryEnv}},
		{"absolute path", "print(open('/etc/hostname').readline())", []Category{CategoryFile}},
		{"home path", "open('~/.ssh/id_rsa')", []Category{CategoryFile}},
		{"parent path", "open('../x')", []Category{CategoryFile}},
		{"file write", "open('out.txt', 'w').write('x')", []Category{CategoryFile}},
		{"several", "import socket, os\nos.system('id')\nopen('/etc/passwd')", []Category{CategoryFile, CategoryNetwork, CategoryProcess}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Scan(c.code)
			if !slices.Equal(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}
