// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  createProduct,
  deleteProductImage,
  getProductImages,
  reorderProductImages,
  setProductImageMain,
  updateProduct,
  uploadProductImage,
} from './services/adminProductApi';
import { fetchCategories } from '@/modules/catalog/services/catalogApi';
import { Button } from '@/components/Button.jsx';
import { ConfirmDialog } from '@/components/ConfirmDialog.jsx';
import { Modal } from '@/components/Modal.jsx';
import { SelectField, TextAreaField, TextField } from '@/components/FormFields.jsx';
import ProductImage from '@/components/ProductImage.jsx';
import { useAuth } from '@/modules/auth/AuthContext.jsx';

const toForm = (p) => ({
  name: p?.name ?? '',
  sku: p?.sku ?? '',
  description: p?.description ?? '',
  price: p?.price != null ? String(p.price) : '',
  stock: p?.stock != null ? String(p.stock) : '0',
  category_id: p?.category_id ?? '',
  image_url: p?.image_url ?? '',
});

function validate(f, isEdit) {
  const e = {};
  if (!f.name.trim()) e.name = 'Nama produk wajib diisi.';
  if (!isEdit && !f.sku.trim()) e.sku = 'SKU wajib diisi.';
  if (!(Number(f.price) > 0)) e.price = 'Harga harus lebih dari 0.';
  const stock = Number(f.stock);
  if (!Number.isInteger(stock) || stock < 0) e.stock = 'Stok harus bilangan bulat, minimal 0.';
  return e;
}

function ProductForm({ product, onClose }) {
  const { hasPermission } = useAuth();
  const queryClient = useQueryClient();
  const [savedProduct, setSavedProduct] = useState(null);
  const currentProduct = product || savedProduct;
  const isEdit = Boolean(currentProduct);
  const productId = currentProduct?.id;
  const [form, setForm] = useState(() => toForm(product));
  const [errors, setErrors] = useState({});
  const [selectedFiles, setSelectedFiles] = useState([]);
  const [previews, setPreviews] = useState([]);
  const [fileError, setFileError] = useState('');
  const [imageActionError, setImageActionError] = useState('');
  const [galleryChanged, setGalleryChanged] = useState(false);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [toDeleteImage, setToDeleteImage] = useState(null);

  const categories = useQuery({ queryKey: ['categories'], queryFn: fetchCategories, staleTime: 5 * 60_000 });
  const galleryQuery = useQuery({
    queryKey: ['product-images', productId],
    queryFn: () => getProductImages(productId),
    enabled: Boolean(productId),
    retry: false,
  });
  const gallery = galleryQuery.data ?? [];
  const mainImage = gallery.find((image) => image.is_main);
  const previewURL = mainImage?.image_url || (galleryChanged ? '' : form.image_url);
  const canEditImages = hasPermission('products:edit');

  useEffect(() => {
    const items = selectedFiles.map((file) => ({ file, url: URL.createObjectURL(file) }));
    setPreviews(items);
    return () => items.forEach((item) => URL.revokeObjectURL(item.url));
  }, [selectedFiles]);

  useEffect(() => {
    if (!galleryChanged || !galleryQuery.isSuccess) return;
    setForm((current) => ({ ...current, image_url: mainImage?.image_url ?? '' }));
  }, [galleryChanged, galleryQuery.isSuccess, mainImage?.image_url]);

  const mutation = useMutation({
    mutationFn: async (payload) => {
      const saved = isEdit
        ? await updateProduct(productId, payload)
        : await createProduct(payload);
      const failedFiles = [];
      const uploadErrors = [];
      let completed = 0;
      for (const file of selectedFiles) {
        try {
          await uploadProductImage(saved.id, file, (event) => {
            if (event.total) setUploadProgress(Math.round((event.loaded / event.total) * 100));
          });
          completed += 1;
        } catch (error) {
          failedFiles.push(file);
          uploadErrors.push(error.message || 'Upload gambar gagal.');
        }
      }
      return { saved, failedFiles, uploadErrors, completed };
    },
    onSuccess: async ({ saved, failedFiles, uploadErrors, completed }) => {
      setSavedProduct(saved);
      setSelectedFiles(failedFiles);
      setUploadProgress(0);
      if (completed) setGalleryChanged(true);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['admin-products'] }),
        queryClient.invalidateQueries({ queryKey: ['catalog'] }),
        queryClient.invalidateQueries({ queryKey: ['product-images', saved.id] }),
      ]);
      if (failedFiles.length) {
        setFileError(`Produk tersimpan, tetapi ${failedFiles.length} gambar gagal diunggah. Klik Simpan produk untuk mencoba lagi. ${uploadErrors[0]}`);
        return;
      }
      onClose();
    },
  });

  const mainMutation = useMutation({
    mutationFn: (imageId) => setProductImageMain(productId, imageId),
    onSuccess: async () => {
      setGalleryChanged(true);
      setImageActionError('');
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['product-images', productId] }),
        queryClient.invalidateQueries({ queryKey: ['admin-products'] }),
        queryClient.invalidateQueries({ queryKey: ['catalog'] }),
        queryClient.invalidateQueries({ queryKey: ['product', productId] }),
      ]);
    },
    onError: (error) => setImageActionError(error.message),
  });

  const reorderMutation = useMutation({
    mutationFn: (imageIds) => reorderProductImages(productId, imageIds),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['product-images', productId] }),
    onError: (error) => setImageActionError(error.message),
  });

  const deleteMutation = useMutation({
    mutationFn: (image) => deleteProductImage(productId, image.id),
    onSuccess: async () => {
      setGalleryChanged(true);
      setToDeleteImage(null);
      setImageActionError('');
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['product-images', productId] }),
        queryClient.invalidateQueries({ queryKey: ['admin-products'] }),
        queryClient.invalidateQueries({ queryKey: ['catalog'] }),
        queryClient.invalidateQueries({ queryKey: ['product', productId] }),
      ]);
    },
    onError: (error) => setImageActionError(error.message),
  });

  const onChange = (e) => setForm((f) => ({ ...f, [e.target.name]: e.target.value }));

  function onSelectImages(event) {
    const files = Array.from(event.target.files ?? []);
    if (!files.length) return;
    const invalid = files.find((file) => !['image/jpeg', 'image/png', 'image/webp'].includes(file.type));
    if (invalid) {
      setFileError('Pilih gambar JPEG, PNG, atau WebP.');
      event.target.value = '';
      return;
    }
    setFileError('');
    setSelectedFiles((current) => [...current, ...files]);
    event.target.value = '';
  }

  function onSubmit(e) {
    e.preventDefault();
    const found = validate(form, isEdit);
    setErrors(found);
    if (Object.keys(found).length) return;
    const payload = {
      name: form.name.trim(),
      description: form.description,
      price: Number(form.price),
      stock: Number(form.stock),
      category_id: form.category_id || null,
      image_url: previewURL,
    };
    if (!isEdit) payload.sku = form.sku.trim();
    setFileError('');
    setUploadProgress(0);
    mutation.mutate(payload);
  }

  function moveImage(image, offset) {
    const index = gallery.findIndex((item) => item.id === image.id);
    const target = index + offset;
    if (target < 0 || target >= gallery.length) return;
    const ordered = [...gallery];
    [ordered[index], ordered[target]] = [ordered[target], ordered[index]];
    reorderMutation.mutate(ordered.map((item) => item.id));
  }

  return (
    <>
      <form onSubmit={onSubmit} noValidate className="space-y-4">
        <TextField label="Nama produk" name="name" value={form.name} onChange={onChange} error={errors.name} />
        <TextField label="SKU" name="sku" value={form.sku} onChange={onChange} error={errors.sku} disabled={isEdit} hint={isEdit ? 'SKU tidak dapat diubah.' : undefined} />
        <TextAreaField label="Deskripsi" name="description" value={form.description} onChange={onChange} />
        <div className="grid grid-cols-2 gap-4">
          <TextField label="Harga (Rp)" name="price" type="number" min="0" step="any" value={form.price} onChange={onChange} error={errors.price} />
          <TextField label="Stok" name="stock" type="number" min="0" step="1" value={form.stock} onChange={onChange} error={errors.stock} />
        </div>
        <SelectField
          label="Kategori"
          name="category_id"
          value={form.category_id}
          onChange={onChange}
          placeholder="Tanpa kategori"
          options={(categories.data ?? []).map((category) => ({ value: category.id, label: category.name }))}
        />

        <section aria-labelledby="product-gallery-title" className="space-y-3 rounded-lg border border-line p-4">
          <h3 id="product-gallery-title" className="font-semibold">Galeri gambar</h3>
          <label htmlFor="product-image-files" className="block text-sm font-medium">Tambah gambar produk</label>
          <input
            id="product-image-files"
            type="file"
            multiple
            accept="image/jpeg,image/png,image/webp"
            onChange={onSelectImages}
            disabled={!canEditImages || mutation.isPending}
            className="block w-full rounded-md border border-line bg-white px-3 py-2 text-sm file:mr-3 file:rounded file:border-0 file:bg-paper file:px-3 file:py-1.5 file:text-sm file:font-medium"
          />
          <p className="text-xs text-ink-soft">
            Pilih beberapa JPEG, PNG, atau WebP (maks. 5 MiB per gambar). Produk disimpan terlebih dahulu, lalu gambar diunggah.
          </p>
          {!canEditImages && <p className="text-xs text-ink-soft">Izin products:edit diperlukan untuk mengelola gambar.</p>}

          {galleryQuery.isPending && productId && <p className="text-sm text-ink-soft">Memuat galeri…</p>}
          {galleryQuery.isError && <p role="alert" className="text-sm text-danger">{galleryQuery.error.message}</p>}
          {previewURL && (
            <div>
              <p className="mb-1 text-xs font-semibold text-ink-soft">Gambar utama</p>
              <ProductImage src={previewURL} alt="Pratinjau gambar utama produk" className="h-40 w-40 rounded-md border border-line bg-paper object-cover" />
            </div>
          )}

          {gallery.length > 0 && (
            <ul aria-label="Urutan galeri produk" className="flex flex-wrap gap-3">
              {gallery.map((image, index) => (
                <li key={image.id} className="w-28 rounded-md border border-line p-2">
                  <ProductImage src={image.image_url} alt={`Gambar produk ${index + 1}`} className="h-24 w-full rounded object-cover" />
                  <p className="mt-1 text-xs font-semibold">{image.is_main ? 'Utama' : `Gambar ${index + 1}`}</p>
                  {canEditImages && (
                    <div className="mt-2 flex flex-wrap gap-1">
                      {!image.is_main && (
                        <Button variant="secondary" className="px-2 py-1 text-xs" onClick={() => mainMutation.mutate(image.id)} disabled={mainMutation.isPending}>
                          Jadikan utama
                        </Button>
                      )}
                      <Button variant="secondary" className="px-2 py-1 text-xs" onClick={() => moveImage(image, -1)} disabled={index === 0 || reorderMutation.isPending} aria-label={`Pindahkan gambar ${index + 1} ke atas`}>↑</Button>
                      <Button variant="secondary" className="px-2 py-1 text-xs" onClick={() => moveImage(image, 1)} disabled={index === gallery.length - 1 || reorderMutation.isPending} aria-label={`Pindahkan gambar ${index + 1} ke bawah`}>↓</Button>
                      <Button variant="danger" className="px-2 py-1 text-xs" onClick={() => setToDeleteImage(image)}>Hapus</Button>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          )}

          {previews.length > 0 && (
            <ul aria-label="Gambar baru yang akan diunggah" className="space-y-2">
              {previews.map(({ file, url }, index) => (
                <li key={`${file.name}-${index}`} className="flex items-center gap-3">
                  <ProductImage src={url} alt={`Pratinjau unggahan ${file.name}`} className="h-16 w-16 rounded border border-line object-cover" />
                  <span className="min-w-0 flex-1 truncate text-sm">{file.name}</span>
                  <Button variant="secondary" onClick={() => setSelectedFiles((current) => current.filter((_, itemIndex) => itemIndex !== index))} disabled={mutation.isPending}>
                    Batal
                  </Button>
                </li>
              ))}
            </ul>
          )}
          {mutation.isPending && selectedFiles.length > 0 && (
            <div className="space-y-1">
              <progress aria-label="Progres upload gambar" max="100" value={uploadProgress} className="h-2 w-full accent-brand" />
              <p className="text-xs text-ink-soft">Mengunggah gambar{uploadProgress > 0 ? ` (${uploadProgress}%)` : '…'}</p>
            </div>
          )}
          {(fileError || imageActionError) && (
            <p role="alert" className="text-sm text-danger">{fileError || imageActionError}</p>
          )}
        </section>

        {mutation.isError && (
          <p role="alert" className="rounded-md bg-danger-tint p-3 text-sm text-danger">{mutation.error.message}</p>
        )}
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button type="submit" loading={mutation.isPending} disabled={Boolean(productId && galleryQuery.isPending) || (selectedFiles.length > 0 && !canEditImages)}>
            Simpan produk
          </Button>
        </div>
      </form>

      <ConfirmDialog
        open={Boolean(toDeleteImage)}
        title="Hapus gambar?"
        message="Gambar akan dihapus dari galeri dan file Drive dijadwalkan untuk dihapus."
        error={deleteMutation.error?.message}
        loading={deleteMutation.isPending}
        onConfirm={() => deleteMutation.mutate(toDeleteImage)}
        onClose={() => {
          setToDeleteImage(null);
          deleteMutation.reset();
        }}
      />
    </>
  );
}

export default function ProductFormModal({ open, product, onClose }) {
  return (
    <Modal open={open} title={product ? 'Ubah produk' : 'Tambah produk'} onClose={onClose}>
      <ProductForm key={product?.id ?? 'new'} product={product} onClose={onClose} />
    </Modal>
  );
}
