// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { within } from '@testing-library/dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeEach, expect, it, vi } from 'vitest';
import ProductFormModal from './ProductFormModal.jsx';

const api = vi.hoisted(() => ({
  createProduct: vi.fn(),
  updateProduct: vi.fn(),
  getProductImages: vi.fn(),
  uploadProductImage: vi.fn(),
  setProductImageMain: vi.fn(),
  reorderProductImages: vi.fn(),
  deleteProductImage: vi.fn(),
}));
const auth = vi.hoisted(() => ({ permissions: ['products:create', 'products:edit'] }));

vi.mock('./services/adminProductApi', () => api);
vi.mock('@/modules/catalog/services/catalogApi', () => ({
  fetchCategories: vi.fn().mockResolvedValue([]),
}));
vi.mock('@/modules/auth/AuthContext.jsx', () => ({
  useAuth: () => ({ hasPermission: (permission) => auth.permissions.includes(permission) }),
}));

function renderForm(product = null) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const onClose = vi.fn();
  render(
    <QueryClientProvider client={queryClient}>
      <ProductFormModal open product={product} onClose={onClose} />
    </QueryClientProvider>,
  );
  return onClose;
}

function fillNewProduct() {
  fireEvent.change(screen.getByLabelText('Nama produk'), { target: { value: 'Produk baru' } });
  fireEvent.change(screen.getByLabelText('SKU'), { target: { value: 'SKU-1' } });
  fireEvent.change(screen.getByLabelText('Harga (Rp)'), { target: { value: '12000' } });
}

beforeEach(() => {
  vi.clearAllMocks();
  auth.permissions = ['products:create', 'products:edit'];
  vi.stubGlobal('URL', {
    ...URL,
    createObjectURL: vi.fn(() => 'blob:product-preview'),
    revokeObjectURL: vi.fn(),
  });
  api.createProduct.mockResolvedValue({ id: 'product-1' });
  api.updateProduct.mockResolvedValue({ id: 'product-1' });
  api.getProductImages.mockResolvedValue([]);
  api.reorderProductImages.mockResolvedValue(undefined);
  api.deleteProductImage.mockResolvedValue(undefined);
});

it('saves a new product before uploading selected gallery files', async () => {
  const imageURL = 'https://drive.google.com/uc?export=view&id=image-1';
  api.uploadProductImage.mockImplementation(async (_productId, _file, onUploadProgress) => {
    onUploadProgress({ loaded: 50, total: 100 });
    return { image_url: imageURL, file_id: 'image-1', name: 'image.webp' };
  });
  const onClose = renderForm();
  const file = new File(['webp-data'], 'product.webp', { type: 'image/webp' });

  fireEvent.change(screen.getByLabelText('Tambah gambar produk'), { target: { files: [file] } });
  expect(screen.getByRole('img', { name: 'Pratinjau unggahan product.webp' })).toHaveAttribute('src', 'blob:product-preview');
  fillNewProduct();
  fireEvent.click(screen.getByRole('button', { name: 'Simpan produk' }));

  await waitFor(() => expect(api.createProduct).toHaveBeenCalledWith({
    name: 'Produk baru',
    sku: 'SKU-1',
    description: '',
    price: 12000,
    stock: 0,
    category_id: null,
    image_url: '',
  }));
  await waitFor(() => expect(api.uploadProductImage).toHaveBeenCalledWith('product-1', file, expect.any(Function)));
  expect(onClose).toHaveBeenCalled();
});

it('keeps failed uploads queued for retry without discarding the preview', async () => {
  api.uploadProductImage.mockRejectedValue(new Error('Upload gagal.'));
  renderForm();
  const file = new File(['png-data'], 'product.png', { type: 'image/png' });
  fireEvent.change(screen.getByLabelText('Tambah gambar produk'), { target: { files: [file] } });
  fillNewProduct();
  fireEvent.click(screen.getByRole('button', { name: 'Simpan produk' }));

  expect(await screen.findByRole('alert')).toHaveTextContent('Produk tersimpan');
  expect(screen.getByRole('alert')).toHaveTextContent('Upload gagal.');
  expect(screen.getByRole('img', { name: 'Pratinjau unggahan product.png' })).toBeInTheDocument();

  api.uploadProductImage.mockResolvedValue({ image_url: 'https://drive.google.com/image', file_id: 'image-1' });
  fireEvent.click(screen.getByRole('button', { name: 'Simpan produk' }));
  await waitFor(() => expect(api.uploadProductImage).toHaveBeenCalledTimes(2));
});

it('preserves a legacy main image URL when editing a product without a gallery', async () => {
  const imageURL = 'https://images.example.com/product.png';
  renderForm({
    id: 'product-1',
    name: 'Produk lama',
    sku: 'SKU-1',
    description: 'Deskripsi',
    price: 12000,
    stock: 2,
    image_url: imageURL,
  });

  await waitFor(() => expect(api.getProductImages).toHaveBeenCalledWith('product-1'));
  const saveButton = screen.getByRole('button', { name: 'Simpan produk' });
  await waitFor(() => expect(saveButton).not.toBeDisabled());
  fireEvent.click(saveButton);
  await waitFor(() => expect(api.updateProduct).toHaveBeenCalledWith('product-1', {
    name: 'Produk lama',
    description: 'Deskripsi',
    price: 12000,
    stock: 2,
    category_id: null,
    image_url: imageURL,
  }));
});

it('allows setting a gallery thumbnail as the main image', async () => {
  api.getProductImages.mockResolvedValue([
    { id: 'image-1', image_url: 'https://drive.google.com/one', is_main: true, sort_order: 0 },
    { id: 'image-2', image_url: 'https://drive.google.com/two', is_main: false, sort_order: 1 },
  ]);
  api.setProductImageMain.mockResolvedValue(undefined);
  renderForm({ id: 'product-1', name: 'Produk', sku: 'SKU', price: 10, stock: 1 });
  await screen.findByRole('button', { name: 'Jadikan utama' });
  fireEvent.click(screen.getByRole('button', { name: 'Jadikan utama' }));
  await waitFor(() => expect(api.setProductImageMain).toHaveBeenCalledWith('product-1', 'image-2'));
});

it('reorders thumbnails using the complete ordered image ID list', async () => {
  api.getProductImages.mockResolvedValue([
    { id: 'image-1', image_url: 'https://drive.google.com/one', is_main: true, sort_order: 0 },
    { id: 'image-2', image_url: 'https://drive.google.com/two', is_main: false, sort_order: 1 },
  ]);
  renderForm({ id: 'product-1', name: 'Produk', sku: 'SKU', price: 10, stock: 1 });
  await screen.findByRole('button', { name: 'Jadikan utama' });
  fireEvent.click(screen.getByRole('button', { name: 'Pindahkan gambar 2 ke atas' }));
  await waitFor(() => expect(api.reorderProductImages).toHaveBeenCalledWith('product-1', ['image-2', 'image-1']));
});

it('requires confirmation before deleting an existing gallery image', async () => {
  api.getProductImages.mockResolvedValue([
    { id: 'image-1', image_url: 'https://drive.google.com/one', is_main: true, sort_order: 0 },
  ]);
  renderForm({ id: 'product-1', name: 'Produk', sku: 'SKU', price: 10, stock: 1 });
  await screen.findByRole('button', { name: 'Hapus', exact: true });
  fireEvent.click(screen.getByRole('button', { name: 'Hapus', exact: true }));
  const dialog = screen.getByRole('dialog', { name: 'Hapus gambar?' });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Hapus' }));
  await waitFor(() => expect(api.deleteProductImage).toHaveBeenCalledWith('product-1', 'image-1'));
});
