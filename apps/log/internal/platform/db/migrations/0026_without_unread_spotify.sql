UPDATE record_claim
   SET data = json_remove(data, '$.href', '$.uri', '$.external_urls', '$.followers.href')
 WHERE source = 'spotify-artist';

UPDATE record_claim
   SET data = json_replace(
         json_remove(data, '$.href', '$.uri', '$.external_urls', '$.preview_url',
                     '$.album.href', '$.album.uri', '$.album.external_urls',
                     '$.linked_from.href', '$.linked_from.uri', '$.linked_from.external_urls'),
         '$.artists', json((SELECT json_group_array(json(json_remove(a.value, '$.href', '$.uri', '$.external_urls')))
                              FROM json_each(record_claim.data, '$.artists') a)),
         '$.album.artists', json((SELECT json_group_array(json(json_remove(a.value, '$.href', '$.uri', '$.external_urls')))
                                    FROM json_each(record_claim.data, '$.album.artists') a)))
 WHERE source = 'spotify-track';

UPDATE record_claim
   SET data = json_replace(
         json_remove(data, '$.href', '$.uri', '$.external_urls', '$.tracks.href'),
         '$.artists', json((SELECT json_group_array(json(json_remove(a.value, '$.href', '$.uri', '$.external_urls')))
                              FROM json_each(record_claim.data, '$.artists') a)),
         '$.tracks.items', json((SELECT json_group_array(json(json_replace(
                                    json_remove(t.value, '$.href', '$.uri', '$.external_urls', '$.preview_url',
                                                '$.linked_from.href', '$.linked_from.uri', '$.linked_from.external_urls'),
                                    '$.artists', json((SELECT json_group_array(json(json_remove(a.value, '$.href', '$.uri', '$.external_urls')))
                                                         FROM json_each(t.value, '$.artists') a)))))
                                  FROM json_each(record_claim.data, '$.tracks.items') t)))
 WHERE source = 'spotify-album';
