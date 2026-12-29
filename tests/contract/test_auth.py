import httpx
import pytest
from client import API


def test_register_login_me_logout(base_url, user):
    login = user.http.post(f"{API}/auth/login", json={"username": user.name, "password": user.password})
    token = login.json()["item"]["token"]
    headers = {"Authorization": f"Bearer {token}"}
    assert user.http.get(f"{API}/auth/me", headers=headers).json()["item"]["user_id"] == user.id
    assert user.http.post(f"{API}/auth/logout", headers=headers).status_code == 200
    assert user.http.get(f"{API}/auth/me", headers=headers).status_code == 401
    # 退出一个登录不影响同一用户的其他登录
    assert user.http.get(f"{API}/auth/me").status_code == 200


def test_register_never_returns_password(user):
    login = user.http.post(f"{API}/auth/login", json={"username": user.name, "password": user.password})
    assert not any("password" in key for key in login.json()["item"]["user"])


def test_duplicate_user_and_wrong_password(user):
    body = {"username": user.name, "email": f"{user.name}@example.com", "password": user.password}
    duplicate = user.http.post(f"{API}/auth/register", json=body)
    assert duplicate.status_code == 400 and duplicate.json()["detail"]
    wrong = user.http.post(f"{API}/auth/login", json={"username": user.name, "password": "wrong"})
    assert wrong.status_code == 401 and wrong.json()["detail"]


@pytest.mark.parametrize("header", [None, "Bearer", "Bearer invalid", "Basic abc"])
@pytest.mark.parametrize("path", ["/auth/me", "/agents", "/files", "/activity"])
def test_missing_or_invalid_token_is_401(base_url, path, header):
    headers = {"Authorization": header} if header else {}
    assert httpx.get(base_url + API + path, headers=headers, trust_env=False).status_code == 401
