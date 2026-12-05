# Manual Test Guide for U02 (Key and Session Persistence)

This guide checks scenario **U02** by hand through the web GUI (and for the demo video). The GUI labels are in Indonesian.

## Prerequisites

1. Run the server and the client in two separate terminals:
   - Terminal 1: `make run-server`
   - Terminal 2: `make run-client`
2. Open `http://127.0.0.1:8081` in a browser.

## Variant A: export, restart, delete the keystore, then import again

1. Open the **Akun** (account) page:
   - Create a new account (for example `u02_demo`, profile `P1` or `P2`) and click **Generate Keys**.
   - Activate the account and check that the initial balance reads close to `Rp0,00`.
2. Open the **Saldo** (balance) page and top up `100000`.
3. Open the **Belanja** (shopping) page and make 2 transactions:
   - `P001`, quantity `2`, discount `COMBO` (reference bill `Rp22.000,00`).
   - `P002`, quantity `1`, no discount (reference bill `Rp8.000,00`).
4. Note the final balance (about `Rp70.000,00`) and the content of the **Riwayat** (history) page (2 transactions).
5. Go back to the **Akun** page and download the four key files into a separate folder:
   - `params.bin`
   - `secret.key`
   - `public.key`
   - `relin.key`
6. Stop the `server` and `client` processes (`Ctrl+C`).
7. Delete or move the account's keystore folder `~/.blindcart/keys/u02_demo` (this simulates moving to another device). Do not delete the server database (`data/blindcart.db`).
8. Start `server` and then `client` again, and reopen `http://127.0.0.1:8081`.
9. On the **Akun** page, in the import section (**Impor Kunci Lokal**), enter the user ID (`u02_demo`) and upload the four exported files without generating new keys.
10. Open the **Saldo** page (CheckBalance) and the **Riwayat** page (GetTransact):
    - Check that the balance is close to `Rp70.000,00` (the same as before the restart).
    - Check that both transactions appear with the same product, quantity, discount code, and bill.

## Variant B: restart without deleting the keystore

1. Stop `server` and `client` (`Ctrl+C`) without deleting `~/.blindcart/keys/`.
2. Start `server` and `client` again.
3. Pick the existing account in the header dropdown, open **Saldo** and **Riwayat**, and check that the data reads immediately without importing or generating keys again.
