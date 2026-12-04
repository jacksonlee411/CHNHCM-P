import unittest

from save_matrix import correct_receipt, recover_attempts


class CorrectionReceiptTests(unittest.TestCase):
    def test_restart_recovers_a_committed_reply_and_an_unsent_attempt_without_reissuing(self):
        route = '/api/v1/departments/department'
        objects = [dict(id='department', kind='department', route=route, originalSource='head1',
                        originalRecords=[dict(recordId='r1', revision='v1', name='旧名')])]
        body = dict(expectedSourceVersion='head1', expectedRecordRevision='v1', changes=dict(name='新名'))
        attempt = dict(type='attempt', phase='evicted', route=route+'/records/r1/correct', body=body)
        entries = [dict(attempt, key='sent'), dict(attempt, key='unsent')]
        replies = dict(sent=dict(outcome='accepted', departmentId='department', sourceVersion='head2',
                                 targetRecordId='r1', targetRevision='v2', currentChanged=False),
                       unsent=dict(outcome='not_applied'))
        class Client:
            def call(self, method, path):
                key = path.split('/')[-2]
                assert method == 'POST' and path == f'/api/v1/departments/submissions/{key}/resolve'
                return dict(replies[key], submissionId=key), 1

        retained = []
        result = recover_attempts(Client(), entries, objects, retained.append)
        self.assertEqual(result['previouslyMissingTerminals'], 2)
        self.assertEqual(result['recoveredNotApplied'], 1)
        self.assertEqual(objects[0]['source'], 'head2')
        self.assertEqual(objects[0]['records'][0], dict(recordId='r1', revision='v2', name='新名'))
        self.assertEqual(objects[0]['originalRecords'][0]['name'], '旧名')
        repeat = recover_attempts(Client(), entries + retained, objects, self.fail)
        self.assertEqual(repeat['previouslyMissingTerminals'], 0)

    def test_correction_identifies_the_submission_object_record_and_new_revisions(self):
        obj=dict(kind='department',id='department',source='old head')
        record=dict(recordId='eleventh',revision='old revision')
        accepted=dict(outcome='accepted',submissionId='request',departmentId='department',
                      sourceVersion='new head',targetRecordId='eleventh',targetRevision='new revision')
        self.assertTrue(correct_receipt(accepted,obj,record,'request'))
        for change in (dict(targetRecordId='twelfth'),dict(departmentId='another'),dict(sourceVersion='old head'),
                       dict(targetRevision='old revision'),dict(submissionId='other request'),dict(outcome='rejected')):
            with self.subTest(change=change):
                self.assertFalse(correct_receipt({**accepted,**change},obj,record,'request'))


if __name__=='__main__':
    unittest.main()
