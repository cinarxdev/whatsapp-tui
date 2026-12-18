package wacli

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func profileFixture(t *testing.T) *store {
	t.Helper()
	dir := t.TempDir()
	makeDB := func(name, schema string, args ...any) {
		db, err := sql.Open("sqlite", filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err = db.Exec(schema, args...); err != nil {
			t.Fatal(err)
		}
	}
	makeDB("session.db", `
	CREATE TABLE whatsmeow_lid_map(lid TEXT PRIMARY KEY,pn TEXT UNIQUE);
	INSERT INTO whatsmeow_lid_map VALUES('42','905550000001'),('51','905550000000');
	CREATE TABLE whatsmeow_contacts(their_jid TEXT PRIMARY KEY,first_name,full_name,push_name,business_name);
	INSERT INTO whatsmeow_contacts VALUES('42@lid','','','Deniz','');`)
	path := filepath.Join(dir, "photo")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	makeDB("wacli.db", `
	CREATE TABLE contacts(jid TEXT PRIMARY KEY,phone,push_name,full_name,first_name,business_name,system_name);
	INSERT INTO contacts VALUES('905550000001@s.whatsapp.net','','','Deniz A.','','Studio','');
	CREATE TABLE contact_aliases(jid TEXT PRIMARY KEY,alias,notes);
	INSERT INTO contact_aliases VALUES('905550000001@s.whatsapp.net','Deni','books');
	CREATE TABLE contact_tags(jid,tag);
	INSERT INTO contact_tags VALUES('42@lid','One'),('905550000001@s.whatsapp.net','Two');
	CREATE TABLE chats(jid TEXT PRIMARY KEY,name,last_message_ts,pinned,archived,muted_until);
	INSERT INTO chats VALUES('905550000001@s.whatsapp.net','Deniz',123,1,1,unixepoch()+3600),
	('a@g.us','A',1,0,0,0),('b@g.us','B',2,0,0,0);
	CREATE TABLE groups(jid TEXT PRIMARY KEY,name,owner_jid,created_ts,linked_parent_jid,left_at);
	INSERT INTO groups VALUES ('a@g.us','A','42@lid',10,'b@g.us',NULL),('b@g.us','B','',0,'',NULL),
	('left@g.us','Left','',0,'',1),('missing@g.us','Missing','',0,'',NULL);
	CREATE TABLE group_participants(group_jid,user_jid,role,PRIMARY KEY(group_jid,user_jid));
	CREATE INDEX by_user ON group_participants(user_jid,group_jid);
	INSERT INTO group_participants VALUES ('a@g.us','42@lid','superadmin'),('a@g.us','51@lid',''),('a@g.us','9@lid',''),
	('b@g.us','905550000001@s.whatsapp.net',''),('b@g.us','905550000000@s.whatsapp.net','admin'),
	('left@g.us','42@lid',''),('left@g.us','51@lid',''),('missing@g.us','42@lid','');
	CREATE TABLE group_member_labels(group_jid,user_jid,label);
	INSERT INTO group_member_labels VALUES('a@g.us','905550000001@s.whatsapp.net','Lead');
	CREATE TABLE labels(id INTEGER PRIMARY KEY,name,active,deleted,order_index);
	INSERT INTO labels VALUES(1,'Work',1,0,2),(2,'Closed',0,0,1),(3,'Gone',1,1,1),(4,'Family',1,0,1),(5,'Message only',1,0,3);
	CREATE TABLE label_associations(label_id,chat_jid,msg_id,labeled);
	INSERT INTO label_associations VALUES(1,'42@lid','',1),(2,'42@lid','',1),(3,'42@lid','',1),(4,'905550000001@s.whatsapp.net',NULL,1),(5,'42@lid','x',1),(5,'42@lid','',0);
	CREATE TABLE status_messages(msg_id,ts,sender_jid,text,media_type,media_caption);
	INSERT INTO status_messages VALUES('old',unixepoch()-86402,'42@lid','expired','',''),
	('new',unixepoch()-10,'905550000001@s.whatsapp.net','','image','sea'),('today',unixepoch()-200,'42@lid','hi','',''),
	('other',unixepoch(),'51@lid','x','','');
	CREATE TABLE messages(chat_jid,msg_id,ts,from_me,text,media_type,starred,local_path,deleted_for_me DEFAULT 0,revoked DEFAULT 0,reaction_to_id,media_caption,filename);
	CREATE INDEX by_chat ON messages(chat_jid,ts);
	INSERT INTO messages(chat_jid,msg_id,ts,from_me,text,media_type,starred,local_path) VALUES
	('42@lid','pic',10,1,'','image',1,?),('42@lid','vid',20,0,'','video',0,'missing'),
	('905550000001@s.whatsapp.net','voice',30,1,'','ptt',0,''),('42@lid','doc',40,0,'','document',0,''),
	('42@lid','link',50,0,'HTTP://example.com','',1,''),('42@lid','link2',60,0,'https://example.org','',0,''),
	('51@lid','else',70,1,'','image',1,'');
	INSERT INTO messages(chat_jid,msg_id,ts,starred,reaction_to_id,deleted_for_me) VALUES('42@lid','reaction',2,1,'pic',0),('42@lid','deleted',3,1,'',1);`, path)
	s := openStore(dir, "905550000000:8@s.whatsapp.net")
	if s == nil {
		t.Fatal("open store")
	}
	t.Cleanup(s.close)
	return s
}

func TestProfileStore(t *testing.T) {
	s := profileFixture(t)
	ctx := context.Background()
	for _, jid := range []string{"42@lid", "905550000001@s.whatsapp.net"} {
		p := s.profile(ctx, jid, "dm")
		if p.Phone != "+90 555 000 00 01" || p.LID != "42@lid" || p.PushName != "Deniz" || p.SavedName != "Deni" || p.Name != "Deni" || p.BusinessName != "Studio" || p.Note != "books" || !reflect.DeepEqual(p.Tags, []string{"One", "Two"}) {
			t.Fatalf("contact %+v", p)
		}
		if !p.Muted || !p.MutedUntil.After(time.Now()) || !p.Pinned || !p.Archived || !reflect.DeepEqual(p.Labels, []string{"Family", "Work"}) {
			t.Fatalf("chat %+v", p)
		}
		if p.Messages != 6 || p.Mine != 2 || p.Theirs != 4 || p.Starred != 2 || p.FirstMessage.Unix() != 10 {
			t.Fatalf("stats %+v", p)
		}
		a := p.Media
		if a.Photos != 1 || a.Videos != 1 || a.Documents != 1 || a.Audio != 1 || a.Links != 2 || len(a.Recent) != 1 || a.Recent[0].ID != "pic" {
			t.Fatalf("media %+v", a)
		}
		if p.StatusCount != 2 || p.LastStatus.ID != "new" || p.LastStatus.Text != "sea" || p.LastStatus.MediaType != "image" {
			t.Fatalf("status %+v", p)
		}
		if !reflect.DeepEqual(p.CommonGroups, []CommonGroup{{"b@g.us", "B", 2}, {"a@g.us", "A", 3}}) {
			t.Fatal(p.CommonGroups)
		}
		p.AddCalls([]CallEvent{{ChatJID: "42@lid", Timestamp: time.Unix(2, 0), Video: true}, {ChatJID: "905550000001@s.whatsapp.net", Timestamp: time.Unix(1, 0)}, {ChatJID: "51@lid"}})
		if p.Calls != 2 || !p.LastCall.Video {
			t.Fatal(p.LastCall)
		}
		page, err := s.mediaPage(ctx, jid, 2, 2)
		if err != nil || len(page) != 2 || page[0].ID != "doc" || page[1].MediaType != MediaAudio {
			t.Fatal(page, err)
		}
	}
	p := s.profile(ctx, "a@g.us", "group")
	if p.Owner != "Deni" || p.Created.Unix() != 10 || p.Community != "B" || p.MyRole != "member" || p.AdminCount != 1 || len(p.Members) != 3 || !p.Members[0].Self || !p.Members[1].Admin || p.Members[1].Label != "Lead" {
		t.Fatalf("group %+v", p)
	}
}

func TestLiveProfileJSON(t *testing.T) {
	var p ChatInfo
	applyProfileData(&p, []byte(`{"about":"Hi"}`), []byte(`{"profile":{"business_name":"Studio","categories":[{"name":"Design"}],"ProfileOptions":{"email":"test@example.org"}}}`))
	if p.About != "Hi" || p.BusinessName != "Studio" || p.Business.Category != "Design" || p.Business.Email != "test@example.org" {
		t.Fatal(p)
	}
}
