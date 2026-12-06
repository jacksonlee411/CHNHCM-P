import time
import unittest
from unittest.mock import patch

from selection_matrix import aggregate, check_captured_members, check_page, limits, operation, visible_ids


class SelectionMeasurementTests(unittest.TestCase):
    def test_visible_code_sort_keeps_underscore_after_uppercase_letters(self):
        rows = [dict(id='a', code='R6_D_00080'), dict(id='b', code='R6_DEPTH_080'), dict(id='c', code='A')]
        self.assertEqual(visible_ids(rows, {'a','b'}), ['b','a'])

    def test_same_count_substitution_outside_the_visible_pages_fails_the_draft(self):
        draft = '548309b5-7707-4df3-ac23-7e903bbe2337'
        instance = 'c7ab6383-d518-421b-a7ce-f879243adc41'
        sample = {'ok': True}
        with patch('selection_matrix.sql', return_value='{"' + draft + '":[137,137,"different"]}'):
            check_captured_members('owned', instance, [(sample, {'draftId':draft})], ['start-large'],
                                   {'start-large': [137,137,'expected']})
        self.assertFalse(sample['ok'])
        self.assertFalse(sample['completeMembershipVerified'])

    def test_capture_and_next_page_use_one_scoped_draft_and_one_cursor(self):
        ids=[str(i) for i in range(41)]
        query=dict(scopeDepartmentId='scope',filterField='departmentPath',filterOperator='contains',filterValue='范围')
        day='2026-12-03'
        summary=dict(draftId='draft',revision=1,selectedCount=len(ids),queryKey='query',canExport=False)
        nodes = {i: dict(id=i, code='code'+i, name='名称'+i, expectedPath='范围 / 名称'+i,
                         pathMode='active', pathBusinessAt=day) for i in ids}
        calls=[]
        class Client:
            def call(self, method, path, body):
                calls.append((method,path,body))
                page=body['page']
                want=ids[(page-1)*20:page*20]
                return dict(pageState='available',businessAt=day,summary=summary,selectedIds=want,memberIds=want,
                            page=dict(page=page,businessAt=day,queryKey='query',
                                      items=[dict(nodes[i], path=dict(departmentPath='范围 / 名称'+i,
                                                  pathMode='active', pathBusinessAt=day, pathVersion='a'*64)) for i in want],
                                      hasMore=True,nextCursor='second' if page==1 else 'third')),1
        def check_after_responses(*args):
            self.assertEqual(len(calls), 2, 'verify both pages after the timed responses')
            return check_page(*args)
        with patch('selection_matrix.check_page', side_effect=check_after_responses):
            sample,draft=operation(Client(),'resolve-path',query,ids,day,time.perf_counter()-.01,nodes,False)
        self.assertTrue(sample['ok'])
        self.assertGreaterEqual(sample['ms'],10)
        self.assertEqual(draft,summary)
        self.assertEqual([p.split('/')[-1] for _,p,_ in calls],['start','resolve'])
        self.assertEqual(calls[1][2],dict(query=query,page=2,pageSize=20,sort='code',draftId='draft',expectedRevision=1,cursor='second'))

    def test_omitted_member_and_duplicate_page_fail_independently_of_count(self):
        ids=[str(i) for i in range(41)]
        for returned in (ids[20:39],ids[:20]):
            page=dict(page=2,businessAt='day',count=41,items=[{'id':i} for i in returned])
            with self.assertRaises(AssertionError):
                check_page(page,ids,2,False,'day',{})

    def test_correct_identity_with_an_incorrect_ancestor_path_fails(self):
        node = dict(id='row', code='code', name='部门', expectedPath='甲 / 部门',
                    pathMode='active', pathBusinessAt='day')
        row = dict(id='row', code='code', name='部门', path=dict(departmentPath='乙 / 部门',
                   pathMode='active', pathBusinessAt='day', pathVersion='a'*64))
        with self.assertRaisesRegex(AssertionError, 'displayed department path differs'):
            check_page(dict(page=1, businessAt='day', count=1, items=[row]), ['row'], 1, False, 'day', {'row':node})

    def test_denominator_and_phase_are_both_required(self):
        sample=dict(ok=True,ms=1700,steps=[dict(status=200)])
        for phase,passed in [('warm',True),('cold',False),('mixed',False)]:
            target=limits('scope-path',20,phase=phase)['stageTargetMS']
            self.assertEqual(aggregate([sample]*200,200,target)['passed'],passed)
        warm=limits('scope-path',20,phase='warm')
        self.assertLess(warm['longTermTargetMS'],1700)
        self.assertFalse(aggregate([],200,2000)['passed'])
        self.assertFalse(aggregate([sample]*199,200,2000)['passed'])
        self.assertFalse(aggregate([sample]*199+[dict(sample,ok=False)],200,2000)['passed'])

    def test_release_and_membership_counts_are_separate_from_business_http(self):
        samples = [
            dict(ok=True, ms=2, steps=[dict(status=200), dict(status=200)],
                 completeMembershipVerified=True, cancelStatus=204),
            dict(ok=False, ms=3, steps=[dict(status=200)], completeMembershipVerified=False, cancelStatus=204),
            dict(ok=False, ms=4, steps=[dict(status=503)]),
        ]
        group = aggregate(samples, 3, 1000)
        self.assertEqual((group['sent'], group['actualHTTP'], group['httpErrors'], group['semanticErrors']), (3, 4, 1, 1))
        self.assertEqual((group['completeDraftsChecked'], group['completeDraftsVerified']), (2, 1))
        self.assertEqual((group['cancelHTTP'], group['draftsReleased']), (2, 2))


if __name__=='__main__':
    unittest.main()
