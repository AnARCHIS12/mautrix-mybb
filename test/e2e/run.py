#!/usr/bin/env python3
"""End-to-end test: real MyBB, real Tuwunel, the bridge between them.

Usage: test/e2e/run.py          (builds, installs, tests, tears down)
       test/e2e/run.py --keep   (leaves the containers running)
"""
import http.cookiejar
import json
import os
import pathlib
import re
import secrets
import shutil
import subprocess
import sys
import time
import urllib.parse
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
RUN = HERE / "run"
FORUM, MATRIX = "http://127.0.0.1:18080", "http://127.0.0.1:18008"
PASSWORD = "E2e" + secrets.token_hex(12)  # MyBB allows 30 characters
ENV = dict(os.environ, E2E_PASSWORD=PASSWORD, E2E_UID=f"{os.getuid()}:{os.getgid()}")


def compose(*args, **kwargs):
    return subprocess.run(["docker", "compose", "-f", str(HERE / "compose.yaml"), *args],
                          env=ENV, check=True, text=True, **kwargs)


def sql(query):
    return compose("exec", "-T", "mybb-db", "mariadb", "-uroot", f"-p{PASSWORD}", "-N", "mybb",
                   "-e", query, capture_output=True).stdout.strip()


def wait(what, probe, limit=90):
    deadline = time.time() + limit
    while time.time() < deadline:
        try:
            result = probe()
            if result:
                return result
        except OSError:
            pass
        time.sleep(1)
    raise AssertionError(f"timed out waiting for {what}")


class Browser:
    """A person using the forum."""

    def __init__(self):
        jar = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))

    def open(self, path, form=None):
        data = urllib.parse.urlencode(form).encode() if form else None
        with self.opener.open(f"{FORUM}/{path}", data, timeout=30) as response:
            return response.read().decode("utf-8", "replace")

    def submit(self, path, form):
        page = self.open("usercp.php?action=options")
        key = re.search(r'my_post_key\s*=\s*[\'"]([0-9a-f]{32})', page).group(1)
        return self.open(path, dict(form, my_post_key=key))

    def attach(self, path, form, name, data, kind):
        page = self.open("usercp.php?action=options")
        key = re.search(r'my_post_key\s*=\s*[\'"]([0-9a-f]{32})', page).group(1)
        fields = dict(form, my_post_key=key, posthash=secrets.token_hex(16), submit="1")
        mark = "----" + secrets.token_hex(8)
        body = b"".join(f'--{mark}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode()
                        for k, v in fields.items())
        body += (f'--{mark}\r\nContent-Disposition: form-data; name="attachments[]"; filename="{name}"\r\n'
                 f'Content-Type: {kind}\r\n\r\n').encode() + data + f"\r\n--{mark}--\r\n".encode()
        request = urllib.request.Request(f"{FORUM}/{path}", body,
                                         {"Content-Type": f"multipart/form-data; boundary={mark}"})
        with self.opener.open(request, timeout=30) as response:
            return response.read()

    def login(self, name):
        page = self.open("member.php?action=login")
        key = re.search(r'name="my_post_key"[^>]*value="([0-9a-f]{32})"', page).group(1)
        self.open("member.php", {"action": "do_login", "my_post_key": key, "username": name,
                                 "password": PASSWORD, "remember": "yes"})


class Person:
    """A Matrix user."""

    def __init__(self, name):
        first = self.call("POST", "register", {"username": name, "password": PASSWORD}, ok=(401,))
        auth = {"type": "m.login.registration_token", "token": PASSWORD, "session": first["session"]}
        body = {"username": name, "password": PASSWORD, "auth": auth}
        done = self.call("POST", "register", body, ok=(200, 401))
        if "access_token" not in done:
            body["auth"] = {"type": "m.login.dummy", "session": first["session"]}
            done = self.call("POST", "register", body)
        self.token, self.id, self.txn = done["access_token"], done["user_id"], 0

    def call(self, method, path, body=None, ok=(200,)):
        request = urllib.request.Request(f"{MATRIX}/_matrix/client/v3/{path}", method=method,
                                         data=None if body is None else json.dumps(body).encode())
        request.add_header("Content-Type", "application/json")
        if getattr(self, "token", None):
            request.add_header("Authorization", f"Bearer {self.token}")
        try:
            with urllib.request.urlopen(request, timeout=30) as response:
                return json.load(response)
        except urllib.error.HTTPError as error:
            if error.code in ok:
                return json.load(error)
            raise AssertionError(f"{method} {path}: {error.code} {error.read()}") from error

    def join(self, room):
        return self.call("POST", f"join/{urllib.parse.quote(room)}", {})["room_id"]

    def send(self, room, body, **extra):
        self.txn += 1
        content = dict({"msgtype": "m.text", "body": body}, **extra)
        return self.call("PUT", f"rooms/{room}/send/m.room.message/t{self.txn}{time.time_ns()}",
                         content)["event_id"]

    def upload(self, data, kind):
        request = urllib.request.Request(f"{MATRIX}/_matrix/media/v3/upload", data,
                                         {"Content-Type": kind, "Authorization": f"Bearer {self.token}"})
        with urllib.request.urlopen(request, timeout=30) as response:
            return json.load(response)["content_uri"]

    def redact(self, room, event):
        self.call("PUT", f"rooms/{room}/redact/{event}/r{time.time_ns()}", {})

    def messages(self, room):
        return self.call("GET", f"rooms/{room}/messages?dir=b&limit=100")["chunk"]

    def find(self, room, needle, sender=None):
        def probe():
            for event in self.messages(room):
                if needle in event.get("content", {}).get("body", "") and (
                        sender is None or event["sender"] == sender):
                    return event
        return wait(f"'{needle}' in Matrix", probe)

    def children(self, space):
        state = self.call("GET", f"rooms/{space}/state")
        return [e["state_key"] for e in state if e["type"] == "m.space.child" and e["content"]]

    def name_of(self, room):
        return self.call("GET", f"rooms/{room}/state/m.room.name")["name"]


def install_forum():
    wait("the forum", lambda: urllib.request.urlopen(f"{FORUM}/install/index.php", timeout=5).read())
    web = Browser()
    step = lambda action, **form: web.open("install/index.php", dict(form, action=action))
    database = {"dbengine": "mysqli", **{f"config[mysqli][{k}]": v for k, v in {
        "dbhost": "mybb-db", "dbuser": "root", "dbpass": PASSWORD, "dbname": "mybb",
        "tableprefix": "mybb_", "encoding": "utf8mb4"}.items()}}
    step("create_tables", **database)
    step("populate_tables")
    step("templates")
    step("configuration")
    step("adminuser", bbname="Essai", bburl="http://mybb", websitename="Essai",
         websiteurl="http://mybb", cookiedomain="", cookiepath="/", contactemail="a@example.org")
    step("final", adminuser="admin", adminpass=PASSWORD, adminpass2=PASSWORD,
         adminemail="a@example.org", pin="")
    result = compose("exec", "-T", "-e", f"E2E_PASSWORD={PASSWORD}", "mybb", "php", "/fixtures.php",
                     capture_output=True).stdout
    assert result.strip().endswith("ok"), result
    sql(f"CREATE USER 'reader'@'%' IDENTIFIED BY '{PASSWORD}'; GRANT SELECT ON mybb.* TO 'reader'@'%'")


def step(text):
    print(f"✓ {text}", flush=True)


def scenario():
    alice = Browser()
    alice.login("Alice")
    alice.submit("newthread.php?fid=2", {"action": "do_newthread", "subject": "Bonjour",
                                         "message": "Premier [b]message[/b]"})
    tid = int(sql("SELECT tid FROM mybb_threads WHERE subject='Bonjour'"))
    secret = sql("SELECT fid FROM mybb_forums WHERE name='Secret'")
    admin = Browser()
    admin.login("admin")
    admin.submit(f"newthread.php?fid={secret}", {"action": "do_newthread", "subject": "Caché",
                                                 "message": "ne doit pas sortir"})

    bruno = Person("bruno")
    root = wait("the root Space", lambda: bruno.call(
        "GET", "directory/room/%23_mybb_forum%3Amatrix.test", ok=(200, 404)).get("room_id"))
    bruno.join(root)
    category = wait("the category Space", lambda: bruno.children(root))[0]
    bruno.join(category)
    rooms = wait("the forum room", lambda: bruno.children(category))
    names = []
    for room_id in rooms:
        bruno.join(room_id)
        names.append(bruno.name_of(room_id))
    assert names == ["My Forum"], names
    room = rooms[0]
    step("catégorie, salon et forum privé absent")

    first = bruno.find(room, "Premier message")
    assert first["sender"].startswith("@_mybb_"), first
    step("sujet du forum reçu dans Matrix sous un compte fantôme")

    thread = {"rel_type": "m.thread", "event_id": first["event_id"],
              "is_falling_back": True, "m.in_reply_to": {"event_id": first["event_id"]}}
    one = bruno.send(room, "Réponse de Bruno", **{"m.relates_to": thread})
    wait("the reply on the forum", lambda: "Réponse de Bruno" in alice.open(f"showthread.php?tid={tid}"))
    assert "via Matrix" in sql(f"SELECT message FROM mybb_posts WHERE tid={tid} AND message LIKE '%de Bruno%'")
    step("réponse Matrix publiée sur le forum par le robot, signée")

    for word in ("Deuxième", "Troisième"):
        bruno.send(room, f"{word} à la suite", **{"m.relates_to": thread})
        wait(word, lambda: sql(f"SELECT COUNT(*) FROM mybb_posts WHERE message LIKE '%{word} à la suite'") == "1")
    step("messages successifs : un post chacun, sans fusion")

    typo = bruno.send(room, f"!MyBB\nLogin Alice {PASSWORD}", **{"m.relates_to": thread})
    time.sleep(6)
    assert sql(f"SELECT COUNT(*) FROM mybb_posts WHERE message LIKE '%{PASSWORD}%'") == "0", typo
    step("commande de connexion mal placée : jamais publiée sur le forum")

    alice.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid,
                                             "subject": "RE: Bonjour", "message": "Alice répond"})
    reply = bruno.find(room, "Alice répond")
    assert reply["content"]["m.relates_to"]["event_id"] == first["event_id"]
    pid = sql("SELECT pid FROM mybb_posts WHERE message='Alice répond'")
    step("réponse du forum placée dans le bon fil")

    alice.submit(f"editpost.php?pid={pid}", {"action": "do_editpost", "pid": pid,
                                             "subject": "RE: Bonjour", "message": "Alice corrige"})
    bruno.find(room, "Alice corrige")
    step("modification du forum reportée")

    alice.submit(f"editpost.php?pid={pid}", {"action": "deletepost", "pid": pid, "delete": "1"})
    wait("the redaction", lambda: all(
        e.get("content", {}).get("body") != "Alice répond"
        for e in bruno.messages(room) if e["event_id"] == reply["event_id"]))
    step("suppression du forum reportée")

    bruno.send(room, "!topic Sujet de Bruno\nOuvert depuis Matrix")
    wait("the new topic", lambda: sql("SELECT COUNT(*) FROM mybb_threads WHERE subject='Sujet de Bruno'") == "1")
    step("nouveau sujet créé depuis Matrix")

    carla = Person("carla")
    carla.join(room)
    bot = "@_mybb_bot:matrix.test"
    chat = carla.call("POST", "createRoom", {"invite": [bot], "is_direct": True,
                                             "preset": "trusted_private_chat"})["room_id"]
    wait("the bot", lambda: bot in carla.call("GET", f"rooms/{chat}/joined_members")["joined"])
    login = carla.send(chat, f"!mybb login Alice {PASSWORD}")
    carla.find(chat, "Compte relié", sender=bot)
    for event in carla.messages(chat):
        if event["event_id"] == login:
            assert PASSWORD not in json.dumps(event), "password left in history"
    step("compte du forum relié, message de connexion effacé")

    own = carla.send(room, "Carla sous son nom", **{"m.relates_to": thread})
    author = wait("the linked reply", lambda: sql(
        "SELECT username FROM mybb_posts WHERE message='Carla sous son nom'"))
    assert author == "Alice", author
    step("message publié sous le compte relié")

    carla.send(room, "Carla encore", **{"m.relates_to": thread})
    author = wait("the relayed reply", lambda: sql(
        "SELECT username FROM mybb_posts WHERE message LIKE '%Carla encore'"))
    assert author == "Matrix", author
    step("message que MyBB fusionnerait : relayé par le robot")

    carla.send(room, "* Carla modifie", **{
        "m.new_content": {"msgtype": "m.text", "body": "Carla modifie"},
        "m.relates_to": {"rel_type": "m.replace", "event_id": own}})
    wait("the edit", lambda: sql("SELECT COUNT(*) FROM mybb_posts WHERE message='Carla modifie'") == "1")
    step("modification Matrix reportée sur le forum")

    carla.redact(room, own)
    wait("the removal", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message='Carla modifie' AND visible=1") == "0")
    step("suppression Matrix reportée sur le forum")

    compose("restart", "bridge", capture_output=True)
    time.sleep(10)
    bodies = [e.get("content", {}).get("body", "") for e in bruno.messages(room)]
    assert sum("Premier message" in b for b in bodies) == 1, bodies
    step("redémarrage sans doublon")

    sql("UPDATE mybb_forums SET password='x' WHERE fid=2")
    wait("the room to close", lambda: room not in bruno.children(category))
    step("forum devenu privé : salon retiré de l'espace")


def personal_scenario():
    """No database access: one person, their own account, private rooms."""
    # A members-only board, as guests see nothing at all.
    compose("exec", "-T", "mybb", "php", "-r",
            "define('IN_MYBB',1); chdir('/var/www/html'); require './global.php';"
            "$db->update_query('usergroups', ['canview' => 0], 'gid=1'); $cache->update_usergroups();",
            capture_output=True)
    alice = Browser()
    alice.login("Alice")
    admin = Browser()
    admin.login("admin")
    admin.submit("newthread.php?fid=2", {"action": "do_newthread", "subject": "Entre membres",
                                         "message": "Réservé [b]aux membres[/b]"})
    tid = sql("SELECT tid FROM mybb_threads WHERE subject='Entre membres'")

    # Short topic lists, so that older threads sit on later pages.
    for number in range(1, 6):
        admin.submit("newthread.php?fid=2", {"action": "do_newthread", "subject": f"Ancien {number}",
                                             "message": f"Vieux message {number}"})
    compose("exec", "-T", "mybb", "php", "-r",
            "define('IN_MYBB',1); chdir('/var/www/html'); require './global.php';"
            "require './inc/functions.php'; $db->update_query('settings', ['value' => '2'], \"name='threadsperpage'\");"
            "rebuild_settings();", capture_output=True)

    dina = Person("dina")
    bot = "@_mybb_bot:matrix.test"
    chat = dina.call("POST", "createRoom", {"invite": [bot], "is_direct": True,
                                            "preset": "trusted_private_chat"})["room_id"]
    wait("the bot", lambda: bot in dina.call("GET", f"rooms/{chat}/joined_members")["joined"])
    dina.send(chat, f"!mybb login Alice {PASSWORD}")
    dina.find(chat, "espace privé", sender=bot)

    joined = {}

    def accept():
        for room_id in dina.call("GET", "sync?timeout=0").get("rooms", {}).get("invite", {}):
            dina.join(room_id)
            joined[dina.name_of(room_id)] = room_id
        return {"Essai", "My Forum", "Secret"} <= set(joined)

    wait("the private space", accept)
    room, space = joined["My Forum"], joined["Essai"]
    assert set(dina.children(space)) >= {room, joined["Secret"]}
    assert dina.call("GET", f"rooms/{space}/state/m.room.avatar")["url"]
    assert dina.call("GET", f"rooms/{room}/state/m.room.join_rules")["join_rule"] == "invite"
    step("mode personnel : espace privé avec logo, salons réservés aux membres compris")

    first = dina.find(room, "aux membres")
    assert "Entre membres" in first["content"]["body"]
    step("sujet lu par les pages, sans accès à la base")
    for number in range(1, 6):
        dina.find(room, f"Vieux message {number}")
    step("sujets anciens des pages suivantes importés")

    thread = {"rel_type": "m.thread", "event_id": first["event_id"]}
    take_over(dina, alice, room, first, tid, thread)
    own = dina.send(room, "Dina depuis Matrix", **{"m.relates_to": thread})
    wait("the reply", lambda: sql("SELECT username FROM mybb_posts WHERE message='Dina depuis Matrix'") == "Alice")
    time.sleep(10)
    assert sum("Dina depuis Matrix" in e.get("content", {}).get("body", "") for e in dina.messages(room)) == 1
    step("réponse publiée sous son propre compte, sans écho")

    mine = sql("SELECT pid FROM mybb_posts WHERE message='Dina depuis Matrix'")
    alice.submit(f"editpost.php?pid={mine}", {"action": "do_editpost", "pid": mine, "subject": "RE",
                                              "message": "Corrigé sur le forum"})
    dina.find(room, "Corrigé sur le forum", sender=dina.id)
    alice.submit(f"editpost.php?pid={mine}", {"action": "do_editpost", "pid": mine, "subject": "RE",
                                              "message": "Dina depuis Matrix"})
    wait("back", lambda: any(e["content"].get("body") == "* Dina depuis Matrix" for e in dina.messages(room)))
    step("message envoyé depuis Matrix puis corrigé sur le forum : reporté")

    admin.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid,
                                             "subject": "RE", "message": "Réponse du forum"})
    reply = dina.find(room, "Réponse du forum")
    assert reply["content"]["m.relates_to"]["event_id"] == first["event_id"]
    pid = sql("SELECT pid FROM mybb_posts WHERE message='Réponse du forum'")
    admin.submit(f"editpost.php?pid={pid}", {"action": "do_editpost", "pid": pid,
                                             "subject": "RE", "message": "Réponse corrigée"})
    dina.find(room, "Réponse corrigée")
    admin.submit(f"editpost.php?pid={pid}", {"action": "deletepost", "pid": pid, "delete": "1"})
    wait("the redaction", lambda: all(
        e.get("content", {}).get("body") != "Réponse du forum"
        for e in dina.messages(room) if e["event_id"] == reply["event_id"]))
    step("réponse, modification et suppression du forum reportées")

    compose("restart", "bridge", capture_output=True)
    time.sleep(5)
    admin.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid,
                                             "subject": "RE", "message": "Après redémarrage"})
    dina.find(room, "Après redémarrage")
    step("après redémarrage, un auteur déjà présent écrit encore")

    dina.send(room, "* Dina corrige", **{
        "m.new_content": {"msgtype": "m.text", "body": "Dina corrige"},
        "m.relates_to": {"rel_type": "m.replace", "event_id": own}})
    wait("the edit", lambda: sql("SELECT COUNT(*) FROM mybb_posts WHERE message='Dina corrige'") == "1")
    dina.redact(room, own)
    wait("the removal", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message='Dina corrige' AND visible=1") == "0")
    dina.send(room, "!topic Sujet de Dina\nOuvert en mode personnel")
    wait("the topic", lambda: sql("SELECT COUNT(*) FROM mybb_threads WHERE subject='Sujet de Dina'") == "1")
    step("modification, suppression et nouveau sujet depuis Matrix")

    time.sleep(2)
    dina.send(room, "Titre tapé simplement\nTexte sous le titre")
    wait("the plain topic", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE subject='Titre tapé simplement' AND message='Texte sous le titre'") == "1")
    step("un simple message ouvre un sujet")

    first_of_two = dina.send(room, "Premier de deux", **{"m.relates_to": thread})
    wait("first", lambda: sql("SELECT COUNT(*) FROM mybb_posts WHERE message='Premier de deux'") == "1")
    dina.send(room, "Second de deux", **{"m.relates_to": thread})
    wait("merge", lambda: sql("SELECT COUNT(*) FROM mybb_posts WHERE message LIKE '%Second de deux%'") == "1")
    time.sleep(5)
    second = dina.find(room, "Second de deux", sender=dina.id)["event_id"]
    dina.send(room, "* Second modifié", **{
        "m.new_content": {"msgtype": "m.text", "body": "Second modifié"},
        "m.relates_to": {"rel_type": "m.replace", "event_id": second}})
    wait("the edit of one part", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message LIKE 'Premier de deux%Second modifié'") == "1")
    step("message réuni par MyBB : une partie modifiée, l'autre intacte")
    time.sleep(3)
    dina.send(room, "* Second retouché", **{
        "m.new_content": {"msgtype": "m.text", "body": "Second retouché"},
        "m.relates_to": {"rel_type": "m.replace", "event_id": second}})
    wait("a second edit of that part", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message LIKE 'Premier de deux%Second retouché'") == "1")
    dina.send(room, "* Second modifié", **{
        "m.new_content": {"msgtype": "m.text", "body": "Second modifié"},
        "m.relates_to": {"rel_type": "m.replace", "event_id": second}})
    wait("a third edit", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message LIKE 'Premier de deux%Second modifié'") == "1")
    step("modifications successives d'une partie")
    time.sleep(3)
    dina.redact(room, first_of_two)
    wait("the removal of one part", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message='Second modifié' AND visible=1") == "1")
    step("message réuni par MyBB : une partie supprimée, l'autre intacte")

    extras(dina, bot, room, first, admin, alice, tid)

    dina.send(chat, "!mybb logout")
    time.sleep(11)
    dina.send(chat, f"!mybb login admin {PASSWORD}")

    def another():
        rooms = []
        for room_id in dina.call("GET", "sync?timeout=0").get("rooms", {}).get("invite", {}):
            dina.join(room_id)
            rooms.append(dina.name_of(room_id))
        return "My Forum" in rooms

    wait("new rooms for the other account", another)
    step("autre compte du forum : nouveaux salons, rien de l'ancien n'est réutilisé")

    eve = Person("eve")
    try:
        eve.join(room)
    except AssertionError:
        step("une autre personne ne peut pas entrer dans le salon")
    else:
        raise AssertionError("a stranger joined a private room")


def extras(dina, bot, room, first, admin, alice, tid):
    """Files, polls, private messages, search and commands."""
    # A 1x1 PNG.
    png = bytes.fromhex("89504e470d0a1a0a0000000d4948445200000001000000010806000000"
                        "1f15c4890000000d49444154789c626001000000ffff03000006000557bfabd40000000049454e44ae426082")
    thread = {"rel_type": "m.thread", "event_id": first["event_id"]}
    uri = dina.upload(png, "image/png")
    dina.send(room, "photo-d'été.png", msgtype="m.image", url=uri, info={"mimetype": "image/png"},
              **{"m.relates_to": thread})
    wait("the attachment on the forum", lambda: sql(
        "SELECT COUNT(*) FROM mybb_attachments WHERE filename='photo-d\\'été.png' AND pid>0") == "1")
    time.sleep(10)
    assert sum(e.get("content", {}).get("body") == "photo-d'été.png" for e in dina.messages(room)) == 1
    step("image envoyée depuis Matrix en pièce jointe, sans écho")

    admin.attach(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Voici un fichier joint"},
                 "notes.txt", b"contenu du fichier", "text/plain")
    received = dina.find(room, "notes.txt")
    assert received["content"]["msgtype"] == "m.file", received
    assert received["content"]["url"].startswith("mxc://")
    step("pièce jointe du forum reçue dans Matrix")

    admin.submit("newthread.php?fid=2", {"action": "do_newthread", "subject": "Un vote",
                                         "message": "Choisissez bien", "postpoll": "1", "numpolloptions": "2"})
    poll_tid = sql("SELECT tid FROM mybb_threads WHERE subject='Un vote'")
    admin.submit("polls.php", {"action": "do_newpoll", "tid": poll_tid, "question": "Quelle couleur ?",
                               "options[1]": "Rouge", "options[2]": "Noir", "polloptions": "2", "timeout": "0"})
    asked = dina.find(room, "Choisissez bien")
    poll = dina.find(room, "2. Noir", sender=bot)
    assert "!vote" in poll["content"]["body"]
    dina.send(room, "!vote 2", **{"m.relates_to": {"rel_type": "m.thread", "event_id": asked["event_id"]}})
    wait("the vote", lambda: sql("SELECT voteoption FROM mybb_pollvotes") == "2")
    step("sondage affiché et vote depuis Matrix")

    admin.submit("private.php", {"action": "do_send", "to": "Alice", "subject": "Entre nous",
                                 "message": "Un secret partagé", "options[savecopy]": "1"})
    private = {}

    def pm_room():
        for room_id in dina.call("GET", "sync?timeout=0").get("rooms", {}).get("invite", {}):
            dina.join(room_id)
            private["id" if dina.name_of(room_id) == "Messages privés" else "other"] = room_id
        return private.get("id")

    pms = wait("the private message room", pm_room)
    message = dina.find(pms, "Un secret partagé")
    time.sleep(31)  # MyBB's flood control for private messages and searches
    dina.send(pms, "Bien reçu depuis Matrix", **{"m.relates_to": {"m.in_reply_to": {"event_id": message["event_id"]}}})
    wait("the answer", lambda: sql(
        "SELECT COUNT(*) FROM mybb_privatemessages WHERE message='Bien reçu depuis Matrix' AND toid=1 AND folder=1") == "1")
    step("message privé reçu dans un salon à part, réponse envoyée")

    dina.send(room, "!search Choisissez")
    dina.find(room, "showthread.php", sender=bot)
    step("recherche du forum depuis Matrix")

    alice.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Écrit sur le forum par Alice"})
    written = dina.find(room, "Écrit sur le forum par Alice")
    answer = lambda target: {"m.relates_to": {"m.in_reply_to": {"event_id": target}}}
    dina.send(room, "!edit Corrigé par commande", **answer(written["event_id"]))
    wait("the command edit", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message='Corrigé par commande'") == "1")
    dina.find(room, "Corrigé par commande", sender=written["sender"])
    dina.send(room, "!delete", **answer(written["event_id"]))
    wait("the command removal", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message='Corrigé par commande' AND visible=1") == "0")
    other = dina.find(room, "Voici un fichier joint")
    dina.send(room, "!delete", **answer(other["event_id"]))
    dina.find(room, "vos propres messages", sender=bot)
    step("!edit et !delete sur ses propres messages seulement")

    dina.send(room, "!pm admin | secret\nne pas publier", **{"m.relates_to": thread})
    dina.find(room, "rien n'a été publié", sender=bot)
    assert sql("SELECT COUNT(*) FROM mybb_posts WHERE message LIKE '%ne pas publier%'") == "0"
    step("commande mal placée : jamais publiée")


def take_over(dina, alice, room, first, tid, thread):
    """Double puppeting: what the account wrote on the forum becomes the person's own."""
    alice.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Avant la double publication"})
    ghost = dina.find(room, "Avant la double publication")
    assert ghost["sender"] != dina.id
    compose("run", "--rm", "--no-deps", "bridge", "-config", "/data/config.yaml",
            "-generate-double-puppet", dina.id, capture_output=True)
    registration = (RUN / "appservices" / "double-puppet.yaml").read_text()
    token = re.search(r"^as_token: (\S+)", registration, re.M).group(1)
    config = (RUN / "config.yaml").read_text()
    (RUN / "config.yaml").write_text(config.replace("matrix:\n", f"matrix:\n  double_puppet_token: \"{token}\"\n"))
    compose("restart", "tuwunel", capture_output=True)
    wait("the homeserver", lambda: urllib.request.urlopen(f"{MATRIX}/_matrix/client/versions", timeout=5).read())
    compose("restart", "bridge", capture_output=True)
    taken = dina.find(room, "Avant la double publication", sender=dina.id)
    assert taken["content"]["m.relates_to"]["event_id"] == first["event_id"]
    step("anciens messages du compte republiés sous le compte Matrix")

    # Someone else answers in between, or MyBB would join the two messages in one.
    admin = Browser()
    admin.login("admin")
    admin.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Entre les deux"})
    alice.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Depuis le forum par moi"})
    written = dina.find(room, "Depuis le forum par moi", sender=dina.id)["event_id"]
    time.sleep(6)
    assert sql("SELECT COUNT(*) FROM mybb_posts WHERE message LIKE '%Depuis le forum par moi%'") == "1"
    step("message écrit sur le forum affiché sous son compte, sans écho")

    dina.send(room, "* Retouché", **{"m.new_content": {"msgtype": "m.text", "body": "Retouché depuis Matrix"},
                                     "m.relates_to": {"rel_type": "m.replace", "event_id": written}})
    wait("the native edit", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message='Retouché depuis Matrix'") == "1")
    dina.redact(room, written)
    wait("the native removal", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message='Retouché depuis Matrix' AND visible=1") == "0")
    step("modification et suppression natives d'un message écrit sur le forum")

    admin.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Encore entre les deux"})
    alice.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Texte [b]en gras[/b]"})
    styled = dina.find(room, "en gras", sender=dina.id)["event_id"]
    dina.send(room, "* aplati", **{"m.new_content": {"msgtype": "m.text", "body": "aplati"},
                                   "m.relates_to": {"rel_type": "m.replace", "event_id": styled}})
    dina.find(room, "serait perdu", sender="@_mybb_bot:matrix.test")
    assert sql("SELECT COUNT(*) FROM mybb_posts WHERE message='Texte [b]en gras[/b]'") == "1"
    step("message mis en forme sur le forum : jamais aplati")

    admin.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Toujours entre les deux"})
    alice.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Ligne une\nLigne deux"})
    lines = dina.find(room, "Ligne deux", sender=dina.id)["event_id"]
    dina.send(room, "* lignes", **{"m.new_content": {"msgtype": "m.text", "body": "Ligne une\nLigne trois"},
                                   "m.relates_to": {"rel_type": "m.replace", "event_id": lines}})
    wait("a multi-line edit", lambda: sql(
        "SELECT COUNT(*) FROM mybb_posts WHERE message LIKE 'Ligne une%Ligne trois'") == "1")
    step("message de plusieurs lignes modifié depuis Matrix")
    admin.submit(f"newreply.php?tid={tid}", {"action": "do_newreply", "tid": tid, "subject": "RE",
                                             "message": "Et moi pour finir"})
    dina.find(room, "Et moi pour finir")


def switch_to_personal():
    config = (RUN / "config.yaml").read_text().replace("full_interval: 4s", "full_interval: 1h\n  recent_interval: 4s")
    (RUN / "config.yaml").write_text("mode: personal\n" + config.replace("@bridge-db:5432/bridge", "@bridge-db:5432/personal"))
    compose("exec", "-T", "bridge-db", "createdb", "-U", "bridge", "personal", capture_output=True)
    compose("restart", "bridge", capture_output=True)


def main():
    shutil.rmtree(RUN, ignore_errors=True)
    (RUN / "appservices").mkdir(parents=True)
    shutil.copy(HERE / "config.yaml", RUN / "config.yaml")
    try:
        compose("down", "-v", capture_output=True)  # always start from nothing
        compose("build", "bridge", capture_output=True)
        compose("run", "--rm", "--no-deps", "bridge",
                "-config", "/data/config.yaml", "-generate-registration", capture_output=True)
        compose("up", "-d", "mybb", "tuwunel", capture_output=True)
        install_forum()
        compose("up", "-d", "bridge", capture_output=True)
        scenario()
        sql("UPDATE mybb_forums SET password='' WHERE fid=2")
        switch_to_personal()
        personal_scenario()
        print("✓ tout passe")
    except (AssertionError, subprocess.CalledProcessError) as error:
        print(f"✕ {error}", file=sys.stderr)
        if isinstance(error, subprocess.CalledProcessError):
            print(error.stdout, error.stderr, file=sys.stderr)
        compose("logs", "--tail", "25", "bridge")
        sys.exit(1)
    finally:
        if "--keep" not in sys.argv:
            compose("down", "-v", capture_output=True)


if __name__ == "__main__":
    main()
