"""Zero-dependency Python 3 client SDK for Atom Cloud SaaS Gateway."""
import json
import urllib.request
from typing import Any, Dict


class AtomCloudClient:
    def __init__(self, base_url: str, api_key: str) -> None:
        self.base_url = base_url.rstrip("/")
        self.headers = {
            "Authorization": f"Bearer {api_key}",
            "Content-Type": "application/json",
        }

    def transfer(self, from_acct: int, to_acct: int, amount: int) -> Dict[str, Any]:
        payload = json.dumps({"from_acct": from_acct, "to_acct": to_acct, "amount": amount}).encode()
        req = urllib.request.Request(f"{self.base_url}/v1/transfers", data=payload, headers=self.headers, method="POST")
        with urllib.request.urlopen(req) as resp:
            return json.loads(resp.read().decode())

    def usage(self) -> Dict[str, Any]:
        req = urllib.request.Request(f"{self.base_url}/v1/usage", headers=self.headers)
        with urllib.request.urlopen(req) as resp:
            return json.loads(resp.read().decode())

    def balance(self, acct: int = 0) -> Dict[str, Any]:
        req = urllib.request.Request(f"{self.base_url}/v1/balance?acct={acct}", headers=self.headers)
        with urllib.request.urlopen(req) as resp:
            return json.loads(resp.read().decode())

    def download_audit_pdf(self, dest_path: str) -> str:
        req = urllib.request.Request(f"{self.base_url}/v1/audit.pdf", headers=self.headers)
        with urllib.request.urlopen(req) as resp, open(dest_path, "wb") as f:
            f.write(resp.read())
        return dest_path
