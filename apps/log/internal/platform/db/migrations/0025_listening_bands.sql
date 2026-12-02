UPDATE setting
  SET value = (
    SELECT json_group_array(
      CASE WHEN json_extract(axis.value, '$.reading.source') = 'spotify'
            AND json_extract(axis.value, '$.reading.field') = 'listening'
        THEN json_set(axis.value, '$.reading', json_object('sort', 'band', 'source', 'spotify', 'field', 'listens', 'floors', json('[]')))
        ELSE json(axis.value)
      END)
    FROM (SELECT key, value FROM json_each(setting.value) ORDER BY key) axis)
  WHERE key = 'axes' AND json_valid(value) AND json_type(value) = 'array';
