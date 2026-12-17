package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func prepare(proxy string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Join(filepath.Dir(exe), "offline", "full")
	list := assets()
	if !verified(filepath.Join(dir, "runtime.tar"), list[0]) {
		return fmt.Errorf("runtime.tar 未通过校验，请将 GitHub ZIP 完整解压后再运行")
	}
	log := func(s string) { fmt.Println("\n" + s) }
	t, err := newTransfers(proxy, log, func(p progress) {
		fmt.Printf("\r%-14s %5.1f / %.1f MB  %5.1f MB/s   ", p.Label, float64(p.Done)/1e6, float64(p.Total)/1e6, float64(p.Rate)/1e6)
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	for _, a := range list[1:] {
		dst := filepath.Join(dir, a.Name)
		if verified(dst, a) {
			log(a.Name + " 已校验，跳过")
			continue
		}
		t.total = a.Size
		log("正在下载 " + a.Name + " · " + strings.Split(a.URL, "/")[2])
		if err := t.fetch(ctx, a, dst); err != nil {
			return err
		}
		if !verified(dst, a) {
			return fmt.Errorf("%s 校验未通过", a.Name)
		}
	}
	fmt.Println("\n三个文件均已通过 SHA-256 校验。将 offline 文件夹合并到 CageX.exe 所在目录，取消勾选“允许联网补齐”，启动完整版。")
	return nil
}

func main() {
	fmt.Println("CageX v0.2.1 | 官方组件下载 · Windows x64 基础离线包专用")
	proxy := os.Getenv("CAGEX_DOWNLOAD_PROXY")
	in := bufio.NewScanner(os.Stdin)
	for {
		if err := prepare(proxy); err == nil {
			return
		} else {
			fmt.Println("\n" + err.Error())
		}
		fmt.Print("如需通过本机 HTTP 或混合代理重试，请输入端口并回车。直接回车退出：")
		if !in.Scan() {
			os.Exit(1)
		}
		proxy = strings.TrimSpace(in.Text())
		if proxy == "" {
			os.Exit(1)
		}
	}
}
