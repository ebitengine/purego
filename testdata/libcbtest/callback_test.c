// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2023 The Ebitengine Authors

#include <stdint.h>
#include <string.h>

typedef int (*callback)(const char *, int);

int callCallback(const void *fp, const char *s) {
    // If the callback corrupts FP, this local variable on the stack will have incorrect value.
    int sentinel = 10101;
    ((callback)(fp))(s, strlen(s));
    return sentinel;
}

typedef int64_t (*callback_9_f32)(
    float, float, float, float, float, float, float, float, float);

int64_t callCallback9Float32(const void *fp) {
    return ((callback_9_f32)(fp))(1.5f, 2.5f, 3.5f, 4.5f, 5.5f, 6.5f, 7.5f, 8.5f, 9.5f);
}

typedef int64_t (*callback_9_f64)(
    double, double, double, double, double, double, double, double, double);

int64_t callCallback9Float64(const void *fp) {
    return ((callback_9_f64)(fp))(1.25, 2.25, 3.25, 4.25, 5.25, 6.25, 7.25, 8.25, 9.25);
}

typedef int64_t (*callback_8_i64_9_f32)(
    int64_t, int64_t, int64_t, int64_t, int64_t, int64_t, int64_t, int64_t,
    float, float, float, float, float, float, float, float, float);

int64_t callCallback8Int64And9Float32(const void *fp) {
    return ((callback_8_i64_9_f32)(fp))(
        1, 2, 3, 4, 5, 6, 7, 8,
        1.5f, 2.5f, 3.5f, 4.5f, 5.5f, 6.5f, 7.5f, 8.5f, 9.5f);
}

typedef int64_t (*callback_18_f32)(
    float, float, float, float, float, float, float, float,
    float, float, float, float, float, float, float, float,
    float, float);

int64_t callCallback18Float32(const void *fp) {
    return ((callback_18_f32)(fp))(
        1.5f, 2.5f, 3.5f, 4.5f, 5.5f, 6.5f, 7.5f, 8.5f,
        9.5f, 10.5f, 11.5f, 12.5f, 13.5f, 14.5f, 15.5f, 16.5f,
        17.5f, 18.5f);
}
