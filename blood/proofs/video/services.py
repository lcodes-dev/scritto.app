"""Stands in for GitHub and Jira, so that the unchanged app connects, imports, comments, merges and completes with nobody's account.

Usage: services.py PORT CERTIFICATE KEY. It answers the parts of the two services' APIs that Scritto calls, with made-up work, until it is stopped.
"""
import json
import re
import ssl
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit

PORT = int(sys.argv[1])
REPOSITORY = "example/ostra-shop"
ME = "nora-lind"
NOW = "2027-01-12T09:41:30"


def comment(author, at, body, **more):
    return {"user": {"login": author}, "created_at": f"{at}Z", "submitted_at": f"{at}Z", "body": body, **more}


def issue(number, title, author, at, body, comments=(), tags=(), due=None, pull=None, reviews=()):
    kind = "pull" if pull else "issues"
    return {
        "id": 9000 + number, "number": number, "title": title, "state": "open", "body": body, "created_at": f"{at}Z", "user": {"login": author},
        "html_url": f"https://github.com/{REPOSITORY}/{kind}/{number}", "repository_url": f"https://api.github.com/repos/{REPOSITORY}",
        "assignees": [] if pull else [{"login": ME}], "labels": [{"name": tag} for tag in tags], "milestone": due and {"due_on": f"{due}T00:00:00Z"},
        "pull_request": pull and {}, "comments": list(comments), "pull": pull and {**pull, "user": {"login": author}}, "reviews": list(reviews),
    }


def pull(branch, commits, files, added, removed, code_comments=0, asks_me=True):
    return {
        "draft": False, "merged": False, "mergeable": True, "mergeable_state": "clean", "commits": commits, "changed_files": files, "additions": added,
        "deletions": removed, "review_comments": code_comments, "requested_reviewers": [{"login": ME}] if asks_me else [], "base": {"ref": "main"},
        "head": {"ref": branch, "sha": f"{commits}{files}{added}", "label": f"example:{branch}", "repo": {"full_name": REPOSITORY}},
    }


ISSUES = {found["number"]: found for found in [
    issue(48, "Faster checkout on phones", "jonas-ostra", "2027-01-11T09:12:00", """Two taps instead of five. Fixes #45.

| On a phone | Before | Now |
|---|---|---|
| Taps to pay | 5 | **2** |
| Time to pay | 48 s | **17 s** |

- [x] The address and the card are on **one page**
- [x] The total stays in view while you scroll
- [x] `CheckoutForm` no longer waits for the shipping rates

Attached: [checkout-before-and-after.pdf](https://github.com/user-attachments/files/18401122/checkout-before-and-after.pdf)""",
          [comment("priya-ostra", "2027-01-11T15:40:00", "Tried it on my old phone and it feels instant.\n\nRecording: [old-phone.mp4](https://github.com/user-attachments/files/18407310/old-phone.mp4)"),
           comment("jonas-ostra", "2027-01-11T16:05:00", "Thanks! The rates now load on their own:\n\n```ts\nconst rates = useShippingRates(address)\nreturn <Total basket={basket} shipping={rates ?? 'later'} />\n```")],
          due="2027-01-12", pull=pull("jonas/checkout", 3, 4, 120, 38, 1),
          reviews=[comment("priya-ostra", "2027-01-12T07:55:00", "Looks good. One small thing on the spacing, see the code.", state="APPROVED")]),
    issue(51, "Load product photos when they come into view", "priya-ostra", "2027-01-11T16:20:00", "The front page goes from 4.1 MB to 600 KB.", due="2027-01-14", pull=pull("priya/lazy-photos", 2, 3, 46, 12)),
    issue(45, "Checkout takes too many taps", ME, "2027-01-08T16:48:00", "Five taps from the basket to a paid order.", tags=["bug"]),
    issue(41, "Gift cards by email", "priya-ostra", "2027-01-06T10:20:00", "People should be able to send a gift card straight to a friend.", tags=["feature"], due="2027-01-15"),
    issue(52, "Prices jump while the page loads", "jonas-ostra", "2027-01-12T07:31:00", """The price comes in after the photo and pushes the button down, so people press the wrong thing.

1. Open the *Moss bowl* on a phone
2. Press **Add to basket** as soon as you see it
3. The button moves and the photo opens instead

Attached: [prices-jump.mp4](https://github.com/user-attachments/files/18412044/prices-jump.mp4) and [layout-shift.csv](https://github.com/user-attachments/files/18412051/layout-shift.csv)""",
          [comment("priya-ostra", "2027-01-12T07:48:00", "Same on my tablet. The photo has no height until it has loaded:\n\n```css\n.product-photo { aspect-ratio: 4 / 3; }\n```"),
           comment("jonas-ostra", "2027-01-12T08:10:00", "That fixes it here. @nora-lind, is 4 : 3 right for all the photos?")],
          tags=["bug", "opening day"], due="2027-01-12"),
]}


def text(words, **marks):
    return {"type": "text", "text": words, "marks": [{"type": kind, **({"attrs": {"href": value}} if kind == "link" else {})} for kind, value in marks.items()]}


def file(name):
    """A link to a file of the issue, as Jira writes one in a text."""
    return text(name, link=f"https://ostra.example/rest/api/3/attachment/content/{name}")


def block(kind, *content, **attributes):
    """A part of a Jira document. Words alone are a text."""
    return {"type": kind, "attrs": attributes, "content": [text(part) if isinstance(part, str) else part for part in content]}


def paragraph(*content):
    return block("paragraph", *content)


def table(*rows):
    return block("table", *[block("tableRow", *[block("tableCell", paragraph(cell)) for cell in row]) for row in rows])


def document(*parts):
    return {"type": "doc", "version": 1, "content": [paragraph(part) if isinstance(part, str) else part for part in parts]}


def person(name):
    return {"accountId": name.lower().replace(" ", "-"), "displayName": name}


def jira(number, title, kind, status, author, at, words, comments=(), due=None):
    return {"id": str(20000 + number), "key": f"SHOP-{number}", "fields": {
        "summary": title, "description": document(*words), "duedate": due, "issuetype": {"name": kind}, "project": {"name": "Ostra shop"}, "creator": person(author), "created": f"{at}.000+0100",
        "status": {"name": status, "statusCategory": {"key": "indeterminate" if status == "In progress" else "new"}},
        "comment": {"comments": [{"author": person(name), "created": f"{when}.000+0100", "body": document(*parts)} for name, when, *parts in comments]},
    }}


JIRA_ISSUES = {found["id"]: found for found in [
    jira(112, "Final price list for opening day", "Task", "In progress", "Maya Okafor", "2027-01-11T11:05:00", [
        paragraph("All 64 pieces of the spring collection. The printer needs it by ", text("Friday 15 January", strong=True), " to start on the cards."),
        table(["Piece", "Without VAT", "With VAT"], ["Moss bowl", "30.40 EUR", "38 EUR"], ["Ember cup", "19.20 EUR", "24 EUR"], ["Fern plate", "25.60 EUR", "32 EUR"]),
        block("taskList", block("taskItem", "Prices of the bowls and cups", state="DONE"), block("taskItem", "Two sizes for the moss bowl", state="TODO")),
        paragraph("Attached: ", file("price-list-v3.xlsx"), " and ", file("card-layout.pdf"))],
        [("Jonas Weber", "2027-01-11T17:30:00", paragraph("The shop reads the prices from the same sheet, so ", text("one list is enough", strong=True), ".")),
         ("Tomás Vega", "2027-01-12T08:20:00", paragraph("The cards fit two prices each. Here is a proof with the bowls: ", file("proof-bowls.pdf")))], "2027-01-12"),
    jira(108, "Opening day newsletter", "Task", "To do", "Maya Okafor", "2027-01-07T10:15:00", ["To the 1,900 people on the list, at 10:00 on the 26th."], due="2027-01-13"),
    jira(115, "Shipping rates for Norway", "Bug", "To do", "Priya Raman", "2027-01-11T14:42:00", ["Orders above 2 kg show the rate for Sweden."], due="2027-01-14"),
    jira(97, "Photos of the green bowls", "Task", "In progress", "Maya Okafor", "2027-01-04T09:30:00", ["Three angles each, on the grey cloth."], due="2027-01-14"),
]}


def answer(method, path, query, sent):
    """What the service answers, or None for something Scritto shouldn't ask for."""
    parts = path.strip("/").split("/")
    if path == "/user":
        return {"login": ME}
    if path == "/search/issues":
        search = query["q"][0]
        wanted = {"assignee": lambda i: i["assignees"], "author": lambda i: i["user"]["login"] == ME, "is:pr review-requested": lambda i: i["pull"]}
        shows = next(shows for words, shows in wanted.items() if words in search)
        return {"items": [found for found in ISSUES.values() if found["state"] == "open" and shows(found)]}
    if path == f"/repos/{REPOSITORY}":
        return {"delete_branch_on_merge": True}
    if path.endswith("/check-runs"):
        return {"check_runs": [{"status": "completed", "conclusion": "success"}]}
    if match := re.fullmatch(f"/repos/{REPOSITORY}/(issues|pulls)/(\\d+)(/\\w+)?", path):
        found = ISSUES[int(match[2])]
        match method, match[3]:
            case "GET", None:
                return found if match[1] == "issues" else found["pull"]
            case "GET", "/comments" | "/reviews":
                return found[match[3][1:]]
            case "POST", "/comments":
                found["comments"].append(comment(ME, "2027-01-12T08:41:30", sent["body"]))
                return {}
            case "PUT", "/merge":
                found["state"], found["pull"]["merged"] = "closed", True
                return {}
    if path == "/rest/api/3/myself":
        return person("Nora Lind")
    if path == "/rest/api/3/search/jql":
        return {"issues": [found for found in JIRA_ISSUES.values() if found["fields"]["status"]["statusCategory"]["key"] != "done"]}
    if path.startswith("/rest/api/3/issue/"):
        found = JIRA_ISSUES[parts[4]]
        match method, parts[5:]:
            case "GET", []:
                return found
            case "GET", ["transitions"]:
                return {"transitions": [{"id": "31", "name": "Done", "to": {"statusCategory": {"key": "done"}}}]}
            case "POST", ["transitions"]:
                found["fields"]["status"] = {"name": "Done", "statusCategory": {"key": "done"}}
                return {}
            case "POST", ["comment"]:
                found["fields"]["comment"]["comments"].append({"author": person("Nora Lind"), "created": f"{NOW}.000+0100", "body": sent["body"]})
                return {}
    return None


class Service(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def respond(self):
        address = urlsplit(self.path)
        text = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        found = answer(self.command, address.path, parse_qs(address.query), json.loads(text) if text else None)
        if found is None:
            print("Not known:", self.command, self.path, file=sys.stderr, flush=True)
        body = json.dumps({"message": "Not found"} if found is None else found).encode()
        self.send_response(404 if found is None else 200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = respond

    def log_message(self, *_):
        pass


server = ThreadingHTTPServer(("127.0.0.1", PORT), Service)
secure = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
secure.load_cert_chain(sys.argv[2], sys.argv[3])
server.socket = secure.wrap_socket(server.socket, server_side=True)
server.serve_forever()
