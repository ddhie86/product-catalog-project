// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
import { request } from '@/services/apiClient';

export async function getAdminCategories() {
  const { data } = await request({ method: 'get', url: '/admin/categories' });
  return data ?? [];
}

export async function createCategory(data) {
  const res = await request({ method: 'post', url: '/admin/categories', data });
  return res.data;
}

export async function updateCategory(id, data) {
  const res = await request({ method: 'put', url: `/admin/categories/${id}`, data });
  return res.data;
}

export function deleteCategory(id) {
  return request({ method: 'delete', url: `/admin/categories/${id}` });
}

export async function uploadCategoryImage(id, file, onUploadProgress) {
  const formData = new FormData();
  formData.append('file', file);
  const res = await request({
    method: 'put',
    url: `/admin/categories/${id}/image`,
    data: formData,
    onUploadProgress,
  });
  return res.data;
}

export function deleteCategoryImage(id) {
  return request({ method: 'delete', url: `/admin/categories/${id}/image` });
}
