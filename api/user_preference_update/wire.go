// wire 对齐 user_preference_update.rs:19：AckEnvelope（status/error_code，无 data），
// 复用 domain/jsonutil 的严格信封。
package user_preference_update

// 信封直接使用 jsonutil.AckEnvelope，无需本地 wire 结构。
