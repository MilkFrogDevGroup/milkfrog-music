package library

import "golang.org/x/sys/unix"

func publishExclusive(old, new string) error { return unix.RenamexNp(old, new, unix.RENAME_EXCL) }
