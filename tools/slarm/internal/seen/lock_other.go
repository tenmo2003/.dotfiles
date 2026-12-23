//go:build !unix

package seen

func Lock(string) (unlock func()) { return func() {} }
