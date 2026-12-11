-- +goose Up
-- +sforum OnlineSafe
-- Unicode usernames need only two characters for common Chinese names. Upgrade only
-- the old recommended value; ASCII mode and operator-chosen minima stay untouched.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '1min';

UPDATE web_options
SET value = '2'
WHERE name = 'identity.username.min_length'
  AND value = '3'
  AND EXISTS (
    SELECT 1
    FROM web_options AS charset
    WHERE charset.name = 'identity.username.charset'
      AND charset.value = 'unicode_letters_numbers'
  );

-- +goose Down
-- +sforum OnlineSafe
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '1min';

UPDATE web_options
SET value = '3'
WHERE name = 'identity.username.min_length'
  AND value = '2'
  AND EXISTS (
    SELECT 1
    FROM web_options AS charset
    WHERE charset.name = 'identity.username.charset'
      AND charset.value = 'unicode_letters_numbers'
  );
