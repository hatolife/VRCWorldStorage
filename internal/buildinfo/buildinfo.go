package buildinfo

const Version = "v0.0.1"

// ビルド時にリンカーから識別情報を設定する。
var Commit = "development"
var Timestamp = "development"

func String() string {
	return Version + "." + Timestamp + "." + Commit
}
