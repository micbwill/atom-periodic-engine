/** Zero-dependency TypeScript / Node 18+ client SDK for Atom Cloud SaaS Gateway. */
export interface TransferReceipt {
  status: string;
  tenant: string;
  transfers_used: number;
  quota_remaining: number;
}

export interface TenantUsage {
  tenant_id: number;
  tenant_name: string;
  atoms_metered: number;
  monthly_quota: number;
  treasury_balance: number;
  treasury_txs: number;
  history_head_seq: number;
}

export class AtomCloudClient {
  private readonly baseUrl: string;
  private readonly headers: Record<string, string>;

  constructor(baseUrl: string, apiKey: string) {
    this.baseUrl = baseUrl.replace(/\/+$/, "");
    this.headers = {
      Authorization: `Bearer ${apiKey}`,
      "Content-Type": "application/json",
    };
  }

  async transfer(fromAcct: number, toAcct: number, amount: number): Promise<TransferReceipt> {
    const res = await fetch(`${this.baseUrl}/v1/transfers`, {
      method: "POST",
      headers: this.headers,
      body: JSON.stringify({ from_acct: fromAcct, to_acct: toAcct, amount }),
    });
    if (!res.ok) throw new Error(`Atom transfer failed: ${res.status} ${await res.text()}`);
    return res.json() as Promise<TransferReceipt>;
  }

  async usage(): Promise<TenantUsage> {
    const res = await fetch(`${this.baseUrl}/v1/usage`, { headers: this.headers });
    if (!res.ok) throw new Error(`Atom usage failed: ${res.status}`);
    return res.json() as Promise<TenantUsage>;
  }

  async balance(acct = 0): Promise<{ account: number; balance: number; tx_count: number; last_seq: number }> {
    const res = await fetch(`${this.baseUrl}/v1/balance?acct=${acct}`, { headers: this.headers });
    if (!res.ok) throw new Error(`Atom balance failed: ${res.status}`);
    return res.json();
  }
}
