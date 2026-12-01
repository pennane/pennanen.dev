UPDATE record_claim
   SET data = json_remove(data, '$.available_markets', '$.album.available_markets')
 WHERE source = 'spotify-track' AND instr(data, '"available_markets"') > 0;

UPDATE record_claim
   SET data = CASE
         WHEN json_type(data, '$.tracks.items') = 'array' THEN json_set(
           json_remove(data, '$.available_markets'),
           '$.tracks.items',
           json((SELECT json_group_array(json(json_remove(t.value, '$.available_markets')))
                   FROM json_each(record_claim.data, '$.tracks.items') t)))
         ELSE json_remove(data, '$.available_markets')
       END
 WHERE source = 'spotify-album' AND instr(data, '"available_markets"') > 0;
