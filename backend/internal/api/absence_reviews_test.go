package api_test

import "testing"

func TestTheHeadLooksFirstWhenTheDoctorAsks(t *testing.T) {
	p := treatWithNumbers(t)
	desk, head := p.person(deskMay...), p.person(headMay...)
	path := p.path("/absence-reviews")

	p.post(desk, path, M{"direction": "tell_head", "reason": "Sống một mình"}).want(403)
	p.post(p.doctor, path, M{"direction": "contact_more", "reason": "Gọi thêm"}).want(422)
	review := p.post(p.doctor, path, M{"direction": "tell_head", "reason": "Sống một mình"}).want(201).id("review.id")
	p.check(p.hears(head, "absence.head_asked") == 1, "the head isn't asked")
	answer := "/api/absence-reviews/" + review.String() + "/head-decision"
	p.put(p.doctor, answer, M{"is_agreed": true, "note": "Đồng ý"}).want(403)
	p.put(head, answer, M{"is_agreed": false, "note": "Gọi thêm"}).want(422)
	p.send("PUT", answer, head.token, M{"is_agreed": false, "note": "Gọi thêm", "contact_by": p.dayIn(3)}).want(200).
		is("review.is_head_agreed", false)
	p.get(p.doctor, path).want(200).has("reviews", 1)
}
