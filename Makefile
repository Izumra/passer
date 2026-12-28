client_build:
	go build -ldflags="-w -s" -o ./build/linux/client_test ./cmd/client/main.go
	GOOS=windows GOARCH=amd64 go build -ldflags="-w -s -H=windowsgui" -o ./build/windows/client_w_x64.exe ./cmd/client/main.go
	GOOS=windows GOARCH=arm64 go build -ldflags="-w -s -H=windowsgui" -o ./build/windows/client_w_arm64.exe ./cmd/client/main.go

server_build:
	CGO_ENABLED=0 go build -ldflags="-w -s" -o ./build/linux/server_test ./cmd/server/main.go
	GOOS=windows GOARCH=amd64 go build -o ./build/windows/server_windows.exe ./cmd/server/main.go

	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-w -s" -o ./build/linux/server_l_arm64 ./cmd/server/main.go

