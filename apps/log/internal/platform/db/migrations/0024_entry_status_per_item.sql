DROP VIEW entry_status;

CREATE VIEW entry_status AS
  SELECT item_id,
         coalesce(json_extract(newest, '$[0]'), 'untriaged') AS status,
         coalesce(json_extract(newest, '$[1]'), 'nobody') AS decided_by,
         json_extract(newest, '$[2]') AS decided_at
  FROM (
    SELECT e.item_id,
           (SELECT json_array(status, said_by, said_at) FROM (
              SELECT c.status, 'ap' AS said_by, c.chosen_at AS said_at
              FROM status_choice c
              JOIN item i ON i.id = c.item_id
              JOIN kind_status k ON k.kind = i.kind AND k.status = c.status
              WHERE c.item_id = e.item_id
              UNION ALL
              SELECT p.value, p.rule, p.changed_at
              FROM proposal p
              JOIN item i ON i.id = p.item_id
              JOIN kind_status k ON k.kind = i.kind AND k.status = p.value
              WHERE p.item_id = e.item_id AND p.subject = 'status' AND p.strength = 'applying')
            ORDER BY coalesce(said_at, '') DESC, said_by = 'ap' DESC, said_by
            LIMIT 1) AS newest
    FROM entry e
  );
