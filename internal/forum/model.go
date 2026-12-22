// Package forum reads a MyBB database and writes to the forum through its own web forms.
package forum

// Forum is a category (Category true) or a forum visible to guests.
type Forum struct {
	ID, ParentID int64
	Name, Topic  string
	Category     bool
	Mark         string // what the index showed, for forums read through the pages
}

// PostRef is the light view of a post used to detect new, changed and removed posts.
type PostRef struct {
	ID, ThreadID, ForumID int64
	Hash                  string
}

type Post struct {
	ID, ThreadID, ForumID, AuthorID int64
	Author, Subject, Message        string
	Timestamp                       int64
	First                           bool
	Hash                            string
}

type User struct {
	ID           int64
	Name, Avatar string
}
