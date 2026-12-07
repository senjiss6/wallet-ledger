ALTER TABLE accounts
    ADD CONSTRAINT accounts_name_currency_key UNIQUE (name, currency);