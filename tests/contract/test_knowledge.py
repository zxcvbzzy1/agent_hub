from client import API, script

GUIDE = "# 差旅制度\n\n出差要提前三天申请。\n\n## 住宿\n\n每晚不超过 600 元，凭发票报销。\n".encode()
ALL, OFF = {"mode": "all", "base_ids": []}, {"mode": "off", "base_ids": []}


def tool_results(user, run_id: str) -> list[dict]:
    items = user.ok(user.http.get(f"{API}/runs/{run_id}/events"))["items"]
    return [item["payload"] for item in items if item["name"] in {"tool.succeeded", "tool.failed"}]


def search_run(user, chat: str, query: str) -> list[dict]:
    _, run_id = user.ask(chat, script(("search_knowledge", {"query": query})))
    user.answer_of(chat, run_id)
    return tool_results(user, run_id)


def test_upload_search_preview_download(user):
    base = user.create_base("制度", "公司的规章制度")
    document = user.add_document(base, "差旅 制度.md", GUIDE)
    assert (document["status"], document["name"], document["size"], document["error"]) == ("ready", "差旅 制度.md", len(GUIDE), "")
    listed = user.ok(user.knowledge("GET"))["items"]
    assert [(item["base_id"], item["document_count"], item["ready_count"]) for item in listed] == [(base, 1, 1)]
    hit = user.search_base(base, "住宿发票")["hits"][0]
    assert hit["document_id"] == document["document_id"] and hit["by_keyword"] and hit["keyword_score"] > 0
    assert hit["chunk"]["heading"] == "差旅制度 / 住宿" and "600 元" in hit["chunk"]["text"]
    path = f"/{base}/documents/{document['document_id']}"
    preview = user.ok(user.knowledge("GET", f"{path}/chunks", params={"start": 1, "limit": 1}))["item"]
    assert [chunk["position"] for chunk in preview["chunks"]] == [1] and preview["document"]["chunk_count"] == 2
    response = user.knowledge("GET", f"{path}/download")
    assert response.content == GUIDE and "attachment" in response.headers["content-disposition"]


def test_same_content_is_not_duplicated(user):
    base = user.create_base()
    first = user.add_document(base, "a.txt", b"hello knowledge")
    again = user.ok(user.upload_document(base, "b.txt", b"hello knowledge"))["item"]
    assert again["existed"] and again["document_id"] == first["document_id"]


def test_bad_files_are_rejected(user):
    base = user.create_base()
    assert user.upload_document(base, "a.exe", b"x").status_code == 400
    assert user.upload_document(base, "a.txt", b"").status_code == 400
    failed = user.add_document(base, "a.pdf", b"not a pdf")
    assert failed["status"] == "failed" and "损坏" in failed["error"]
    path = f"/{base}/documents/{failed['document_id']}"
    assert user.knowledge("POST", f"{path}/retry").status_code == 200
    assert user.upload_document(base, "big.txt", b"a" * (52 << 20)).status_code == 413


def test_edit_and_delete(user):
    base = user.create_base()
    renamed = user.ok(user.knowledge("PATCH", f"/{base}", json={"name": "新名称"}))["item"]
    assert (renamed["name"], renamed["description"]) == ("新名称", "")
    assert user.knowledge("PATCH", f"/{base}", json={"name": " "}).status_code == 400
    document = user.add_document(base, "a.txt", GUIDE)
    assert user.knowledge("DELETE", f"/{base}/documents/{document['document_id']}").status_code == 200
    assert user.search_base(base, "住宿")["hits"] == []
    assert user.knowledge("DELETE", f"/{base}").status_code == 200
    assert user.knowledge("GET", f"/{base}/documents").status_code == 404


def test_other_users_cannot_reach_it(user, other):
    base = user.create_base()
    document = user.add_document(base, "a.txt", GUIDE)
    path = f"/{base}/documents/{document['document_id']}"
    for method, target, options in (
            ("PATCH", f"/{base}", {"json": {"name": "x"}}), ("DELETE", f"/{base}", {}), ("GET", f"/{base}/documents", {}),
            ("DELETE", path, {}), ("POST", f"{path}/retry", {}), ("GET", f"{path}/chunks", {}), ("GET", f"{path}/download", {})):
        assert other.knowledge(method, target, **options).status_code == 404, (method, target)
    assert other.upload_document(base, "b.txt", b"x").status_code == 404
    assert other.search_base(base, "住宿")["hits"] == [] and other.ok(other.knowledge("GET"))["items"] == []
    chat = other.create_conversation(other.create_agent(), knowledge={"mode": "selected", "base_ids": [base]})
    assert search_run(other, chat, "住宿") == []


def test_conversation_scope_decides_what_agents_can_search(user, agent):
    base, hidden = user.create_base("制度"), user.create_base("其他")
    user.add_document(base, "差旅.md", GUIDE)
    user.add_document(hidden, "其他.txt", "住宿 MEMO-hidden".encode())
    chat = user.create_conversation(agent)
    item = user.ok(user.http.get(f"{API}/conversations/{chat}"))["item"]
    assert item["knowledge"] == ALL
    assert "MEMO-hidden" in str(search_run(user, chat, "住宿"))

    chosen = {"mode": "selected", "base_ids": [base]}
    changed = user.ok(user.http.patch(f"{API}/conversations/{chat}", json={"knowledge": chosen}))["item"]
    assert changed["knowledge"] == chosen
    results = search_run(user, chat, "住宿")
    assert results[0]["success"] and "600 元" in str(results) and "MEMO-hidden" not in str(results)
    assert f"](/knowledge/{base}?doc=" in results[0]["respond"]["results"][0]["citation"]

    _, run_id = user.ask(chat, script(("search_knowledge", {"query": "住宿"})) + "\n[[cite]]")
    assert user.answer_of(chat, run_id).startswith("出处：[差旅.md") and tool_results(user, run_id)

    user.ok(user.knowledge("DELETE", f"/{base}"))
    assert search_run(user, chat, "住宿") == []  # 选择的已经删除，不会变成全部
    user.ok(user.http.patch(f"{API}/conversations/{chat}", json={"knowledge": OFF}))
    assert search_run(user, chat, "住宿") == []
    assert user.http.patch(f"{API}/conversations/{chat}", json={"knowledge": {"mode": "some"}}).status_code == 400
