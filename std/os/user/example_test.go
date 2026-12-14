package user_test

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"strconv"
)

var _ = errors.New
var _ = os.Getuid
var _ = strconv.Itoa

func ExampleCurrent() {
	u, err := user.Current()
	fmt.Println(err)
	fmt.Println(u.Uid == strconv.Itoa(os.Getuid()), u.Gid == strconv.Itoa(os.Getgid()))
	fmt.Println(u.Username != "", u.HomeDir == os.Getenv("HOME"))
	u2, err := user.Lookup(u.Username)
	fmt.Println(err, u2.Uid == u.Uid, u2.Name == u.Name, u2.HomeDir == u.HomeDir)
	u3, err := user.LookupId(u.Uid)
	fmt.Println(err, u3.Username == u.Username)
	ids, err := u.GroupIds()
	found := false
	for _, id := range ids {
		if id == u.Gid {
			found = true
		}
	}
	fmt.Println(err, found)
	// Output:
	// <nil>
	// true true
	// true true
	// <nil> true true true
	// <nil> true
	// <nil> true
}

func ExampleLookup() {
	root, err := user.Lookup("root")
	// Its full name is the OS's ("System Administrator" on darwin).
	fmt.Println(root.Uid, root.Gid, root.Username, root.Name != "", err)
	r2, err := user.LookupId("0")
	fmt.Println(r2.Username, err)
	_, err = user.Lookup("no-such-user-xyz")
	fmt.Println(err)
	var ue user.UnknownUserError
	fmt.Println(errors.As(err, &ue))
	_, err = user.LookupId("98765")
	fmt.Println(err)
	// Output:
	// 0 0 root true <nil>
	// root <nil>
	// user: unknown user no-such-user-xyz
	// true
	// user: unknown userid 98765
}

func ExampleLookupGroup() {
	g, err := user.LookupGroupId("0")
	fmt.Println(g.Gid, g.Name != "", err)
	g2, err := user.LookupGroup(g.Name)
	fmt.Println(g2.Gid, g2.Name == g.Name, err)
	_, err = user.LookupGroup("no-such-group-xyz")
	fmt.Println(err)
	_, err = user.LookupGroupId("98765")
	fmt.Println(err)
	// Output:
	// 0 true <nil>
	// 0 true <nil>
	// group: unknown group no-such-group-xyz
	// group: unknown groupid 98765
}

func ExampleUnknownUserError() {
	var zu user.User
	var zg user.Group
	fmt.Printf("%q %q\n", zu.Username, zg.Name)
	_, err := user.Lookup("no-such-user-xyz")
	var e1 user.UnknownUserError
	fmt.Println(errors.As(err, &e1), err.Error())
	_, err = user.LookupId("98765")
	var e2 user.UnknownUserIdError
	fmt.Println(errors.As(err, &e2), err.Error())
	_, err = user.LookupGroup("no-such-group-xyz")
	var e3 user.UnknownGroupError
	fmt.Println(errors.As(err, &e3), err.Error())
	_, err = user.LookupGroupId("98765")
	var e4 user.UnknownGroupIdError
	fmt.Println(errors.As(err, &e4), err.Error())
	// Output:
	// "" ""
	// true user: unknown user no-such-user-xyz
	// true user: unknown userid 98765
	// true group: unknown group no-such-group-xyz
	// true group: unknown groupid 98765
}
