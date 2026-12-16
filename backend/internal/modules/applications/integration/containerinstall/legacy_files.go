package containerinstall

// legacyFile identifies a file published by the 0.49.0 installer.
// The inventory covers the published source ZIPs that shipped managed files.
// Skills are the unmodified SKILL.md bytes. Commands are the reproducible
// linux/amd64 and linux/arm64 builds from the 0.49.0 container build script
// (Go 1.24.7, CGO disabled, trimpath, buildvcs=false, -s -w -X main.version).
// Never derive trusted identities from the files being replaced.
type legacyFile struct {
	name, build, sha256, arm64 string
}

// legacyFiles returns the trusted inventory for a source release, or nil for any other version.
func legacyFiles(id, version string) []legacyFile {
	switch id + "@" + version {
	case "browser@0.6.7", "browser@0.6.8":
		return []legacyFile{
			{"browser", "", "f468820d084b84fabdea43a6844a930b54361eeecccfd6747298f8168e53bec3", ""},
		}

	case "browser@0.7.0":
		return []legacyFile{
			{"browser", "", "be2abe331a2af7ad604eb2fef57dde8261e184c3c0a58033ad31c9f6e0a54e75", ""},
			{"remote-browser", "0.7.0+2e34560e62e25cea", "e22109717a6ebe965974a8498089f541551cc392396da6eaab9352983509b207", "5cabc655def44d768a8d3e6c5fccdc220971b91aa24276a92d306c9b59530d64"},
		}

	case "browser@1.0.0":
		return []legacyFile{
			{"browser", "", "be2abe331a2af7ad604eb2fef57dde8261e184c3c0a58033ad31c9f6e0a54e75", ""},
			{"remote-browser", "1.0.0+3fb414b5d25dbc45", "faeb8ddd5dc9085cb65ebdd2099514e589829c37345624a07f379ac3086a6dd5", "ef1a658986d8b3a84031ee4c14e4af51b87a1d42ca2916198976b57eede7e69c"},
		}

	case "file-manager@1.0.0":
		return []legacyFile{
			{"file-manager", "1.0.0+47923314816318a4", "4fa7d3a459e34ccb59e5d568910fed9e0edafb3d24f979a4bc1d1e966cb5b222", "e9302dfbacffff4ece866fe5d3a7495964dd69b970ecfd639a42a9f777ed0bf8"},
		}

	case "file-manager@6":
		return []legacyFile{
			{"file-manager", "6+4b34d0477a135932", "ea1a5bb8d6a8302f99f537d002f79a04da2cbc227bb46fc48e65d91ad7ee8a45", "84f4717f38048c9bfddc03dfdddee3c2995f7114c79254630dd49aba7a4fdfe2"},
		}

	case "git-history@1.0.0":
		return []legacyFile{
			{"git-history", "1.0.0+a954e3d54a9c1d6a", "e9d4cac5a2e047ba756d3c3c5a5c35b93b8d8bb2496e2ac1253f2d234aaf86e4", "8fe0c54fca6a618569b050dcedfba6fa2c052a5ab9ab25e9ad8ff0ad2c3f64de"},
		}

	case "git-history@1":
		return []legacyFile{
			{"git-history", "1+e2b42cbb33cd599b", "921318aeb6c354297d4085b6e0449f4b70d8de672162943fe318c1f0e287ddb5", "d28fb2ebe534ef5b9613105c4cecf8ab965fc0bed48a550dad21b5f992d220e2"},
		}

	case "hello-remote@1.0.0":
		return []legacyFile{
			{"hello-remote-inspector", "", "5bc116d312f1a2d0c3981fc1768af3074c37c79865542ab396f5dce5b70baa04", ""},
			{"hello-remote-info", "1.0.0+42041a307fe071bd", "3a10182136ba727bb7c534cebf5f7b16c48fa599c2d9b33679ffa8b46c89632d", "55b611c9fed42d3919c2f39be1edf0c5880491f8f4afc8cb69ef4bb527c4f7f0"},
			{"hello-remote-service", "1.0.0+42041a307fe071bd", "865b57d3bda563f041e1779bc1e48656053d40b387b571247157cb762731c794", "269a4f0654797fa55ef5c58fbb0a59697bf8dca162dbad208ddf695f3a5793e8"},
		}

	case "hello-remote@14":
		return []legacyFile{
			{"hello-remote-inspector", "", "5bc116d312f1a2d0c3981fc1768af3074c37c79865542ab396f5dce5b70baa04", ""},
			{"hello-remote-info", "14+e34b07f7c37e178e", "f8f3a67b215f5e38e9d78a111afdd31f9e5505fe0cb8b4c880448d7440740f6c", "561982a85b145e0ccfb8b3bbd25fa0f5f979c8fb0c828851b576a1627dd077af"},
			{"hello-remote-service", "14+e34b07f7c37e178e", "1c7a0f383b5e2926f9422eebd765fc2461362c9d878ae3621cce3d232489b97c", "5124eee3c9814334c9dcd2ffd35aefb42ff918c9aea9971e80ca8432d8998b9e"},
		}

	case "hello-remote@15":
		return []legacyFile{
			{"hello-remote-inspector", "", "5bc116d312f1a2d0c3981fc1768af3074c37c79865542ab396f5dce5b70baa04", ""},
			{"hello-remote-info", "15+e34b07f7c37e178e", "1b0b9d2e888c5c4d245e3739e289b994ae00c93d198eb646b0c691ec7e44d7b6", "998efcc46eca89f6a2e39cf6e5ca86e54f73bcd9b491cd28ba0779e1564ad3c3"},
			{"hello-remote-service", "15+e34b07f7c37e178e", "5c5b3bf8e3550982deec24786c206316d454e4a41e47548ba5c7ee1a309b161c", "3cdeac2df6d97945d99a2ab46d411d7cb8143e9c0213f1dd8aa7c39bf94db406"},
		}

	case "scheduled-tasks@1.0.0", "scheduled-tasks@5", "scheduled-tasks@6":
		return []legacyFile{
			{"scheduled-tasks", "", "6385d7aefc4a7cfd5238fc232ad9beef6a0ebb5da53d95bcb99c5ea58a651935", ""},
		}

	case "terminal@1.0.0":
		return []legacyFile{
			{"remote-terminal", "1.0.0+d161384d5fb73376", "bdf97f6a3478af06b79c9b2d8abc3b6e5812aa187e999c07f49609e870576c50", "7016bcd42c968a84b3cb249190f4e9380f52c5db7c5150db1458bcdc4a0a2ed7"},
		}

	case "terminal@4":
		return []legacyFile{
			{"remote-terminal", "4+74ecba5cae07ea15", "d8a194b0ce1d8ac54b4aa080f08ecd278e89e8b70f98bc6685726b19f3f6319d", "c6ad3c0256de6ebb1820fe3a6e1593cac2ca4529fe7e7b9ac1feeb92a1c49858"},
		}
	}

	return nil
}
