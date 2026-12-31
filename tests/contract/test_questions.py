"""智能体通过 ask_user 提问，发起人回答后继续执行。"""
from concurrent.futures import ThreadPoolExecutor

ANSWERS = [
    {"question_id": "q1", "selected_option_ids": ["o2"], "text": ""},
    {"question_id": "q2", "selected_option_ids": [], "text": "尽快"},
]


def test_question_shape_and_card(user, chat):
    message, run_id = user.ask(chat, "[[ask]]")
    question = user.wait_question(run_id)
    assert (question["kind"], question["status"], question["run_id"]) == ("question", "pending", run_id)
    assert [q["type"] for q in question["questions"]] == ["single", "text"]
    # 选择题自动追加“其他”
    assert [o["label"] for o in question["questions"][0]["options"]] == ["红色", "蓝色", "其他"]
    assert "execution_token" not in question
    assert user.message(chat, message["message_id"])["status"] == "running"
    card = next(m for m in user.messages(chat)["items"] if m["metadata"].get("source") == "human_question")
    assert card["metadata"]["question"]["status"] == "pending"
    user.cancel_run(run_id)


def test_answer_resumes_the_same_run(user, chat):
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        _, run_id = user.ask(chat, "[[ask]]")
        stream.wait("human.confirmation.requested")
        body = user.ok(user.answer(user.wait_question(run_id), ANSWERS))
        assert body["item"]["status"] != "pending"
        stream.wait("human.confirmation.resolved")
        assert user.answer_of(chat, run_id) == "契约回复：ask"
    text = body["message"]["content_parts"][0]["text"]
    assert "蓝色" in text and "尽快" in text
    assert user.questions(run_id) == []


def test_answer_with_attachment(user, chat):
    _, run_id = user.ask(chat, "[[ask]]")
    record = user.upload("answer.txt", b"answer")
    body = user.ok(user.answer(user.wait_question(run_id), ANSWERS, [record["file_id"]]))
    assert [p["file_id"] for p in body["message"]["content_parts"] if p["type"] == "file"] == [record["file_id"]]
    assert user.answer_of(chat, run_id) == "契约回复：ask"


def test_repeated_answer_is_idempotent(user, chat):
    _, run_id = user.ask(chat, "[[ask]]")
    question = user.wait_question(run_id)
    with ThreadPoolExecutor(4) as pool:
        bodies = [user.ok(r) for r in pool.map(lambda _: user.answer(question, ANSWERS), range(4))]
    assert len({body["message"]["message_id"] for body in bodies}) == 1
    user.answer_of(chat, run_id)
    answers = [m for m in user.messages(chat)["items"] if m["metadata"].get("source") == "human_answer"]
    assert len(answers) == 1


def test_invalid_answers_keep_the_question_open(user, chat):
    _, run_id = user.ask(chat, "[[ask]]")
    question = user.wait_question(run_id)
    unknown = [{**ANSWERS[0], "selected_option_ids": ["o9"]}, ANSWERS[1]]
    for answers in (ANSWERS[:1], unknown):
        assert user.answer(question, answers).status_code == 400
    assert user.questions(run_id)[0]["status"] == "pending"
    user.ok(user.answer(question, ANSWERS))


def test_only_the_initiator_can_answer(user, other, chat):
    _, run_id = user.ask(chat, "[[ask]]")
    question = user.wait_question(run_id)
    assert other.answer(question, ANSWERS).status_code == 404
    user.cancel_run(run_id)


def test_cancelled_run_rejects_answers(user, chat):
    message, run_id = user.ask(chat, "[[ask]]")
    question = user.wait_question(run_id)
    assert user.cancel_run(run_id).status_code == 202
    user.wait_status(chat, message["message_id"], "cancelled")
    assert user.answer(question, ANSWERS).status_code == 409
