CREATE TABLE
  credit_default_category_migration (
    category_id INTEGER PRIMARY KEY REFERENCES categories (id)
  );

CREATE TEMP TABLE credit_category_missing_users (user_id INTEGER PRIMARY KEY);

INSERT INTO
  credit_category_missing_users (user_id)
SELECT
  u.id
FROM
  users u
WHERE
  NOT EXISTS (
    SELECT
      1
    FROM
      categories c
    WHERE
      c.user_id = u.id
      AND lower(
        replace (
          replace (
            replace (
              replace (
                replace (replace (trim(c.name), 'Ã', 'a'), 'ã', 'a'),
                'É',
                'e'
              ),
              'é',
              'e'
            ),
            'Í',
            'i'
          ),
          'í',
          'i'
        )
      ) IN ('cartao de credito', 'cartao', 'credito')
  );

INSERT INTO
  categories (user_id, name)
SELECT
  user_id,
  'Cartão de Crédito'
FROM
  credit_category_missing_users;

INSERT INTO
  credit_default_category_migration (category_id)
SELECT
  c.id
FROM
  categories c
  JOIN credit_category_missing_users m ON m.user_id = c.user_id
WHERE
  c.name = 'Cartão de Crédito'
  AND c.system_key IS NULL;

DROP TABLE credit_category_missing_users;