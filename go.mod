module lombada

go 1.26.0

require (
	github.com/rivo/uniseg v0.4.7
	github.com/skip2/go-qrcode v0.0.0
	golang.org/x/image v0.1.0
	golang.org/x/sys v0.51.0
	golang.org/x/term v0.1.0
	golang.org/x/text v0.45.0
	gopkg.in/yaml.v3 v3.0.1
)

replace github.com/rivo/uniseg => /root/deps/uniseg

replace golang.org/x/image => /root/deps/image

replace golang.org/x/sys => /root/deps/sys

replace golang.org/x/term => /root/deps/term

replace golang.org/x/text => /root/deps/text

replace gopkg.in/yaml.v3 => /root/deps/yaml

replace github.com/skip2/go-qrcode => /root/deps/go-qrcode
