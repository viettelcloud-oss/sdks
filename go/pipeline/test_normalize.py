import unittest

import normalize


def secret(**extra):
    return {'type': 'string', 'minLength': 8, 'writeOnly': True, **extra}


def ref(name):
    return {'$ref': f'#/components/schemas/{name}'}


def json_content(schema):
    return {'content': {'application/json': {'schema': schema}}}


def spec_with(schemas=None, paths=None, request_bodies=None, responses=None):
    components = {}
    if schemas is not None:
        components['schemas'] = schemas
    if request_bodies is not None:
        components['requestBodies'] = request_bodies
    if responses is not None:
        components['responses'] = responses
    spec = {}
    if components:
        spec['components'] = components
    if paths is not None:
        spec['paths'] = paths
    return spec


def post_op(req_schema=None, resp_schema=None):
    op = {'responses': {}}
    if req_schema is not None:
        op['requestBody'] = json_content(req_schema)
    if resp_schema is not None:
        op['responses']['200'] = json_content(resp_schema)
    return {'post': op}


class RequiredWriteOnlyTest(unittest.TestCase):
    def run_pass(self, spec):
        log = []
        normalize.pass_required_write_only(spec, log)
        return log

    def test_annotates_required_write_only_on_request_only_schema(self):
        spec = spec_with(
            schemas={'CreateSchema': {
                'type': 'object',
                'required': ['psk'],
                'properties': {'psk': secret()},
            }},
            paths={'/vpns': post_op(req_schema=ref('CreateSchema'))},
        )

        log = self.run_pass(spec)

        psk = spec['components']['schemas']['CreateSchema']['properties']['psk']
        self.assertEqual(psk, {
            'type': 'string',
            'minLength': 8,
            'writeOnly': True,
            'x-go-type-skip-optional-pointer': True,
            'x-omitempty': False,
        })
        self.assertIn('CreateSchema.psk', log[1])

    def test_keeps_optional_write_only_untouched(self):
        spec = spec_with(
            schemas={'UpdateSchema': {
                'type': 'object',
                'properties': {'password': secret()},
            }},
            paths={'/users': post_op(req_schema=ref('UpdateSchema'))},
        )

        self.run_pass(spec)

        password = spec['components']['schemas']['UpdateSchema']['properties']['password']
        self.assertEqual(password, secret())

    def test_skips_response_only_schema(self):
        spec = spec_with(
            schemas={'CliSecretSchema': {
                'type': 'object',
                'required': ['secret'],
                'properties': {'secret': secret()},
            }},
            paths={'/cli-secret': {'get': {'responses': {
                '200': json_content(ref('CliSecretSchema')),
            }}}},
        )

        log = self.run_pass(spec)

        field = spec['components']['schemas']['CliSecretSchema']['properties']['secret']
        self.assertEqual(field, secret())
        self.assertEqual(log, ['write-only     : annotated 0 required request '
                               'properties'])

    def test_skips_shared_request_and_response_schema(self):
        spec = spec_with(
            schemas={
                'UserSchema': {
                    'type': 'object',
                    'required': ['password'],
                    'properties': {'password': secret()},
                },
            },
            paths={'/users': post_op(
                req_schema=ref('UserSchema'),
                resp_schema=ref('UserSchema'),
            )},
        )

        self.run_pass(spec)

        password = spec['components']['schemas']['UserSchema']['properties']['password']
        self.assertEqual(password, secret())

    def test_skips_transitive_child_shared_with_response(self):
        spec = spec_with(
            schemas={
                'CreateReq': {
                    'type': 'object',
                    'required': ['auth'],
                    'properties': {'auth': ref('AuthConfig')},
                },
                'DetailResp': {
                    'type': 'object',
                    'required': ['auth'],
                    'properties': {'auth': ref('AuthConfig')},
                },
                'AuthConfig': {
                    'type': 'object',
                    'required': ['token'],
                    'properties': {'token': secret()},
                },
            },
            paths={'/items': post_op(
                req_schema=ref('CreateReq'),
                resp_schema=ref('DetailResp'),
            )},
        )

        self.run_pass(spec)

        token = spec['components']['schemas']['AuthConfig']['properties']['token']
        self.assertEqual(token, secret())

    def test_annotates_transitive_request_only_child_schema(self):
        spec = spec_with(
            schemas={
                'CreateReq': {
                    'type': 'object',
                    'required': ['auth'],
                    'properties': {'auth': {'oneOf': [ref('BasicAuth')]}},
                },
                'BasicAuth': {
                    'type': 'object',
                    'required': ['password'],
                    'properties': {'password': secret()},
                },
            },
            paths={'/auth': post_op(req_schema=ref('CreateReq'))},
        )

        self.run_pass(spec)

        password = spec['components']['schemas']['BasicAuth']['properties']['password']
        self.assertTrue(password['x-go-type-skip-optional-pointer'])
        self.assertFalse(password['x-omitempty'])

    def test_annotates_nested_object_in_request_schema(self):
        spec = spec_with(
            schemas={'Parent': {
                'type': 'object',
                'properties': {'auth': {
                    'type': 'object',
                    'required': ['token'],
                    'properties': {'token': secret()},
                }},
            }},
            paths={'/parents': post_op(req_schema=ref('Parent'))},
        )

        self.run_pass(spec)

        token = spec['components']['schemas']['Parent']['properties']['auth']['properties']['token']
        self.assertTrue(token['x-go-type-skip-optional-pointer'])
        self.assertFalse(token['x-omitempty'])

    def test_annotates_inline_request_body_and_skips_inline_response(self):
        req_body = {
            'type': 'object',
            'required': ['password'],
            'properties': {'password': secret()},
        }
        resp_body = {
            'type': 'object',
            'required': ['secret'],
            'properties': {'secret': secret()},
        }
        spec = spec_with(
            paths={'/users': post_op(req_schema=req_body, resp_schema=resp_body)},
        )

        self.run_pass(spec)

        self.assertTrue(req_body['properties']['password']['x-go-type-skip-optional-pointer'])
        self.assertFalse(req_body['properties']['password']['x-omitempty'])
        self.assertEqual(resp_body['properties']['secret'], secret())

    def test_annotates_component_request_body(self):
        body = {
            'type': 'object',
            'required': ['token'],
            'properties': {'token': secret()},
        }
        spec = spec_with(
            request_bodies={'TokenBody': json_content(body)},
        )

        self.run_pass(spec)

        self.assertTrue(body['properties']['token']['x-go-type-skip-optional-pointer'])
        self.assertFalse(body['properties']['token']['x-omitempty'])

    def test_ignores_explicit_write_only_false(self):
        spec = spec_with(
            schemas={'CreateSchema': {
                'type': 'object',
                'required': ['name'],
                'properties': {'name': {'type': 'string', 'writeOnly': False}},
            }},
            paths={'/items': post_op(req_schema=ref('CreateSchema'))},
        )

        log = self.run_pass(spec)

        name = spec['components']['schemas']['CreateSchema']['properties']['name']
        self.assertEqual(name, {'type': 'string', 'writeOnly': False})
        self.assertEqual(log, ['write-only     : annotated 0 required request '
                               'properties'])

    def test_preserves_explicit_extensions_and_is_idempotent(self):
        spec = spec_with(
            schemas={'CreateSchema': {
                'type': 'object',
                'required': ['psk', 'custom'],
                'properties': {
                    'psk': secret(),
                    'custom': secret(**{
                        'x-go-type-skip-optional-pointer': False,
                        'x-omitempty': True,
                    }),
                },
            }},
            paths={'/vpns': post_op(req_schema=ref('CreateSchema'))},
        )

        first_log = self.run_pass(spec)
        second_log = self.run_pass(spec)

        props = spec['components']['schemas']['CreateSchema']['properties']
        self.assertFalse(props['custom']['x-go-type-skip-optional-pointer'])
        self.assertTrue(props['custom']['x-omitempty'])
        self.assertIn('CreateSchema.psk', first_log[1])
        self.assertEqual(second_log, ['write-only     : annotated 0 required '
                                      'request properties'])

    def test_ignores_required_name_with_no_property(self):
        spec = spec_with(
            schemas={'Odd': {
                'type': 'object',
                'required': ['missing'],
                'properties': {},
            }},
            paths={'/odd': post_op(req_schema=ref('Odd'))},
        )

        log = self.run_pass(spec)

        self.assertEqual(log, ['write-only     : annotated 0 required request '
                               'properties'])


if __name__ == '__main__':
    unittest.main()
