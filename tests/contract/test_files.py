from client import API


def test_upload_attach_download(user, chat):
    record = user.upload("说明 文档.txt", "附件内容 MEMO-file".encode())
    assert (record["original_name"], record["size"], record["status"]) == ("说明 文档.txt", 22, "pending")
    message = user.send(chat, "[[echo]] 看附件", [record["file_id"]])
    part = next(p for p in message["content_parts"] if p["type"] == "file")
    assert part["file_id"] == record["file_id"] and part["name"] == "说明 文档.txt"
    listed = user.ok(user.http.get(f"{API}/files"))["items"]
    assert [item["file_id"] for item in listed] == [record["file_id"]]
    response = user.download(record["file_id"])
    assert response.content.decode() == "附件内容 MEMO-file"
    assert response.headers["x-content-type-options"] == "nosniff"
    assert "attachment" in response.headers["content-disposition"]


def test_run_with_attachment_finishes(user, chat):
    record = user.upload("a.txt", b"hello")
    _, run_id = user.ask(chat, "[[echo]] 处理附件", [record["file_id"]])
    assert user.answer_of(chat, run_id) == "契约回复：echo"


def test_pending_file_belongs_to_the_uploader(user, other, chat):
    record = user.upload("private.txt", b"secret")
    assert other.download(record["file_id"]).status_code == 404
    assert other.delete_file(record["file_id"]).status_code == 404
    assert user.download(record["file_id"]).content == b"secret"


def test_cannot_attach_someone_elses_file(user, other, chat):
    record = other.upload("theirs.txt", b"theirs")
    assert user.post_message(chat, "[[echo]]", [record["file_id"]]).status_code == 400
    assert user.messages(chat)["items"] == []


def test_deleted_file_is_gone(user):
    record = user.upload("gone.txt", b"gone")
    assert user.delete_file(record["file_id"]).status_code == 200
    assert user.download(record["file_id"]).status_code in {404, 410}


def test_path_characters_in_name_do_not_escape(user):
    record = user.upload("../../etc/passwd", b"x")
    assert user.download(record["file_id"]).content == b"x"


def test_unknown_file_is_404(user):
    assert user.download("00000000-0000-4000-8000-000000000000").status_code == 404
