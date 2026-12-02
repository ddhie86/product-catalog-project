// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  createCategory,
  deleteCategoryImage,
  updateCategory,
  uploadCategoryImage,
} from './services/adminCategoryApi';
import { Button } from '@/components/Button.jsx';
import { ConfirmDialog } from '@/components/ConfirmDialog.jsx';
import { Modal } from '@/components/Modal.jsx';
import { TextField } from '@/components/FormFields.jsx';
import ProductImage from '@/components/ProductImage.jsx';
import { useAuth } from '@/modules/auth/AuthContext.jsx';

function CategoryForm({ category, onClose }) {
  const { hasPermission } = useAuth();
  const queryClient = useQueryClient();
  const [savedCategory, setSavedCategory] = useState(null);
  const currentCategory = category || savedCategory;
  const isEdit = Boolean(currentCategory);
  const [name, setName] = useState(category?.name ?? '');
  const [imageURL, setImageURL] = useState(category?.image_url ?? '');
  const [selectedFile, setSelectedFile] = useState(null);
  const [previewURL, setPreviewURL] = useState('');
  const [validationError, setValidationError] = useState('');
  const [imageError, setImageError] = useState('');
  const [uploadProgress, setUploadProgress] = useState(0);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const canEditImage = hasPermission('categories:edit');

  useEffect(() => {
    if (!selectedFile) {
      setPreviewURL('');
      return undefined;
    }
    const objectURL = URL.createObjectURL(selectedFile);
    setPreviewURL(objectURL);
    return () => URL.revokeObjectURL(objectURL);
  }, [selectedFile]);

  const mutation = useMutation({
    mutationFn: (payload) => (isEdit ? updateCategory(currentCategory.id, payload) : createCategory(payload)),
    onSuccess: async (saved) => {
      setSavedCategory(saved);
      await invalidateCategoryData(queryClient);
      if (selectedFile) {
        try {
          setImageError('');
          const updated = await uploadCategoryImage(saved.id, selectedFile, (event) => {
            if (event.total) setUploadProgress(Math.round((event.loaded / event.total) * 100));
          });
          setImageURL(updated.image_url ?? '');
          setSelectedFile(null);
          await invalidateCategoryData(queryClient);
          onClose();
        } catch (error) {
          setImageError(`Kategori tersimpan, tetapi gambar gagal diunggah. Klik Simpan kategori untuk mencoba lagi. ${error.message}`);
        } finally {
          setUploadProgress(0);
        }
        return;
      }
      onClose();
    },
  });

  const removeMutation = useMutation({
    mutationFn: deleteCategoryImage,
    onSuccess: async () => {
      setImageURL('');
      setConfirmRemove(false);
      await invalidateCategoryData(queryClient);
    },
    onError: (error) => setImageError(error.message),
  });

  function onSelectImage(event) {
    const file = event.target.files?.[0];
    if (!file) return;
    if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type)) {
      setImageError('Pilih gambar JPEG, PNG, atau WebP.');
      event.target.value = '';
      return;
    }
    setImageError('');
    setSelectedFile(file);
    event.target.value = '';
  }

  function onSubmit(e) {
    e.preventDefault();
    const trimmedName = name.trim();
    if (!trimmedName) {
      setValidationError('Nama kategori wajib diisi.');
      return;
    }
    if (trimmedName.length > 255) {
      setValidationError('Nama kategori maksimal 255 karakter.');
      return;
    }
    setValidationError('');
    mutation.mutate({ name: trimmedName });
  }

  const shownImage = previewURL || imageURL;

  return (
    <>
      <form onSubmit={onSubmit} noValidate className="space-y-4">
        <TextField
          label="Nama kategori"
          name="name"
          value={name}
          maxLength={255}
          onChange={(e) => setName(e.target.value)}
          error={validationError}
          autoFocus
        />
        <section aria-labelledby="category-image-title" className="space-y-2 rounded-lg border border-line p-4">
          <h3 id="category-image-title" className="font-semibold">Gambar kategori</h3>
          <label htmlFor="category-image-file" className="block text-sm font-medium">Pilih gambar</label>
          <input
            id="category-image-file"
            type="file"
            accept="image/jpeg,image/png,image/webp"
            onChange={onSelectImage}
            disabled={!canEditImage || mutation.isPending || removeMutation.isPending}
            className="block w-full rounded-md border border-line bg-white px-3 py-2 text-sm file:mr-3 file:rounded file:border-0 file:bg-paper file:px-3 file:py-1.5 file:text-sm file:font-medium"
          />
          <p className="text-xs text-ink-soft">JPEG, PNG, atau WebP hingga 5 MiB. Gambar diunggah setelah kategori disimpan.</p>
          {!canEditImage && <p className="text-xs text-ink-soft">Izin categories:edit diperlukan untuk mengelola gambar.</p>}
          {shownImage && <ProductImage src={shownImage} alt="Pratinjau gambar kategori" className="h-32 w-32 rounded-md border border-line bg-paper object-cover" />}
          {selectedFile && (
            <div className="flex items-center justify-between gap-2 text-sm">
              <span className="truncate">{selectedFile.name}</span>
              <Button variant="secondary" onClick={() => setSelectedFile(null)} disabled={mutation.isPending}>Batal</Button>
            </div>
          )}
          {canEditImage && imageURL && !selectedFile && currentCategory && (
            <Button variant="danger" onClick={() => setConfirmRemove(true)} disabled={removeMutation.isPending}>
              Hapus gambar kategori
            </Button>
          )}
          {mutation.isPending && selectedFile && (
            <div className="space-y-1">
              <progress aria-label="Progres upload gambar kategori" max="100" value={uploadProgress} className="h-2 w-full accent-brand" />
              <p className="text-xs text-ink-soft">Mengunggah gambar{uploadProgress > 0 ? ` (${uploadProgress}%)` : '…'}</p>
            </div>
          )}
          {imageError && <p role="alert" className="text-sm text-danger">{imageError}</p>}
        </section>
        {mutation.isError && <p role="alert" className="rounded-md bg-danger-tint p-3 text-sm text-danger">{mutation.error.message}</p>}
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button type="submit" loading={mutation.isPending} disabled={Boolean(selectedFile && !canEditImage)}>
            Simpan kategori
          </Button>
        </div>
      </form>

      <ConfirmDialog
        open={confirmRemove}
        title="Hapus gambar kategori?"
        message="Gambar akan dihapus dan file Drive dijadwalkan untuk dihapus."
        error={removeMutation.error?.message}
        loading={removeMutation.isPending}
        onConfirm={() => removeMutation.mutate(currentCategory.id)}
        onClose={() => {
          setConfirmRemove(false);
          removeMutation.reset();
        }}
      />
    </>
  );
}

async function invalidateCategoryData(queryClient) {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: ['categories'] }),
    queryClient.invalidateQueries({ queryKey: ['catalog'] }),
    queryClient.invalidateQueries({ queryKey: ['admin-products'] }),
  ]);
}

export default function CategoryFormModal({ open, category, onClose }) {
  return (
    <Modal open={open} title={category ? 'Ubah kategori' : 'Tambah kategori'} onClose={onClose}>
      <CategoryForm key={category?.id ?? 'new'} category={category} onClose={onClose} />
    </Modal>
  );
}
