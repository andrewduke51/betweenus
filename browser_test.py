"""Run via BROWSER_TEST=1 go test. Synthetic fixture only."""
import sys
from playwright.sync_api import sync_playwright

with sync_playwright() as p:
    browser = p.chromium.launch()
    ctx = browser.new_context(permissions=["clipboard-read", "clipboard-write"])
    page = ctx.new_page()
    page.set_default_timeout(5000)
    requests = []
    page.on("request", lambda r: requests.append(r))
    page.goto(sys.argv[1])
    assert page.input_value("#ttl") == "86400"
    assert page.locator("#ttl option").evaluate_all("os => os.map(o => o.value)") == ["3600","86400","604800"]
    message = "private-canary <script> & hello"
    page.fill("#message", message)
    page.click("#create")
    page.click("#copy")
    page.wait_for_function("document.querySelector('#status').textContent === 'Copied.'")
    link = page.input_value("#link")
    assert page.evaluate("navigator.clipboard.readText()") == link
    assert set(next(r for r in requests if r.url.endswith("/wrap")).post_data_json) == {"nonce","ciphertext","ttl"}
    for n in range(2):
        page.goto(link)
        page.wait_for_selector("#reveal")
        assert len([r for r in requests if r.url.endswith("/reveal")]) == n
        page.click("#reveal")
        if n == 0:
            page.wait_for_selector("#plain:not(:empty)")
            assert page.text_content("#plain") == message
        else:
            page.wait_for_selector("text=Poof!")
    assert all(message not in (r.post_data or "") and "#" not in r.url for r in requests)
    page = ctx.new_page()
    page.set_default_timeout(5000)
    page.goto(link)
    page.route("**/reveal", lambda route: route.abort())
    page.click("#reveal")
    page.wait_for_selector("text=Connection or service problem")
    assert page.is_enabled("#reveal")
    browser.close()
