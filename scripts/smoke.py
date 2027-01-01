"""Run with the local Compose stack or the two development servers."""

import json
import urllib.error
import urllib.request


def request(model, text, status):
    data = {"model": model, "messages": [{"role": "user", "content": text}]}
    req = urllib.request.Request(
        "http://127.0.0.1:8100/v1/chat/completions",
        data=json.dumps(data).encode(),
        headers={"Content-Type": "application/json"},
    )
    try:
        response = urllib.request.urlopen(req, timeout=6)
    except urllib.error.HTTPError as exc:
        response = exc
    with response:
        body = json.load(response)
        assert response.status == status, body
        assert response.headers["X-Request-ID"]
        if status == 429:
            assert response.headers["Retry-After"] == "5"
        return body


if __name__ == "__main__":
    assert request("mock-a", "hello", 200)["provider"] == "alpha"
    assert request("mock-b", "hello", 200)["provider"] == "beta"
    request("missing", "hello", 404)
    request("mock-b", "", 422)
    request("mock-a", "/limit", 429)
    request("mock-a", "/invalid", 502)
    request("mock-a", "/slow", 504)
    print("All seven gateway checks passed.")
