package api

import "github.com/danielgtaylor/huma/v2/validation"

// People see these when a form breaks a rule of the API. The rules left in English can only be
// broken by a client that sends the wrong kind of data.
func init() {
	validation.MsgExpectedRFC3339DateTime = "Ngày giờ không hợp lệ."
	validation.MsgExpectedRFC3339Date = "Ngày không hợp lệ."
	validation.MsgExpectedRFC3339Time = "Giờ không hợp lệ."
	validation.MsgExpectedRFC5322Email = "Địa chỉ email không hợp lệ.%.0v" // Leaves the technical reason out.
	validation.MsgExpectedRFC5322EmailBare = "Địa chỉ email không hợp lệ."
	validation.MsgExpectedNumber = "Hãy nhập một số."
	validation.MsgExpectedInteger = "Hãy nhập một số nguyên."
	validation.MsgExpectedArrayItemsUnique = "Không được chọn trùng."
	validation.MsgExpectedMinimumNumber = "Giá trị nhỏ nhất là %v."
	validation.MsgExpectedExclusiveMinimumNumber = "Giá trị phải lớn hơn %v."
	validation.MsgExpectedMaximumNumber = "Giá trị lớn nhất là %v."
	validation.MsgExpectedExclusiveMaximumNumber = "Giá trị phải nhỏ hơn %v."
	validation.MsgExpectedMinLength = "Cần ít nhất %d ký tự."
	validation.MsgExpectedMaxLength = "Tối đa %d ký tự."
	validation.MsgExpectedMatchPattern = "Nội dung bị trống hoặc không đúng định dạng.%.0s" // Leaves the pattern out.
	validation.MsgExpectedBePattern = "Nội dung không được để trống.%.0s"
	validation.MsgExpectedMinItems = "Hãy chọn ít nhất %d mục."
	validation.MsgExpectedMaxItems = "Chỉ được chọn tối đa %d mục."
	validation.MsgExpectedRequiredProperty = "Thiếu thông tin bắt buộc: %s."
}
